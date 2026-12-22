// Chrome for Testing with an isolated profile and the packaged MV3 extension.
// Only the disposable manifest pre-grants the optional bookmarks permission.
import { createHash } from "node:crypto";
import { createServer, request } from "node:http";
import { spawn, execFileSync } from "node:child_process";
import { once } from "node:events";
import { readFile, writeFile, glob, mkdtemp } from "node:fs/promises";
import { setTimeout as delay } from "node:timers/promises";
import { resolve } from "node:path";

const [upstream, work] = process.argv.slice(2);
if (!/^http:\/\/127\.0\.0\.1:\d+$/.test(upstream) || !resolve(work).startsWith(resolve(".scratch/temp") + "/pairing.")) throw Error("expected isolated test");
// Drop one response after the site has committed. The extension still uses
// its normal fetch, local operation journal and retry path.
let dropNext = false, offline = false;
const proxy = createServer((req, res) => {
  if (req.url === "/drop-next-apply") {
    dropNext = true;
    return res.end();
  }
  if (req.url === "/reconnect") {
    offline = false;
    return res.end();
  }
  if (offline && req.url.startsWith("/bookmark/api/bookmark/sync/")) return res.destroy();
  if (!req.url.startsWith("/")) return res.destroy();
  const site = request(upstream + req.url, { method: req.method, headers: req.headers }, response => {
    if (dropNext && req.url === "/bookmark/api/bookmark/sync/apply") {
      dropNext = false;
      offline = true;
      response.resume();
      return res.destroy();
    }
    res.writeHead(response.statusCode, response.headers);
    response.pipe(res);
  });
  site.on("error", () => res.destroy());
  req.pipe(site);
});
proxy.listen(0, "127.0.0.1");
await once(proxy, "listening");
proxy.unref();
const origin = "http://127.0.0.1:" + proxy.address().port;
execFileSync("bash", ["scripts/package-plugin.sh", work + "/plugin.zip", origin]);
execFileSync("unzip", ["-q", work + "/plugin.zip", "-d", work + "/plugin"]);
const manifest = work + "/plugin/manifest.json";
const data = JSON.parse(await readFile(manifest));
data.permissions.push(...data.optional_permissions);
delete data.optional_permissions;
await writeFile(manifest, JSON.stringify(data));
const profile = await mkdtemp(work + "/profile-");
const [cached] = await Array.fromAsync(glob(process.env.HOME + "/.cache/ms-playwright/chromium-*/chrome-linux*/chrome"));
if (!process.env.CHROME && !cached) throw Error("Set CHROME to the Chrome for Testing executable");
// Shorten the socket path on Linux without leaving the isolated test directory.
const tmp = "/proc/" + process.pid + "/cwd/.scratch/temp/" + work.split("/").at(-1);
const chrome = spawn(process.env.CHROME || cached, [
  "--headless=new", "--no-first-run", "--disable-background-networking", "--disable-sync", "--remote-debugging-port=0",
  "--user-data-dir=" + profile, "--disable-extensions-except=" + work + "/plugin", "--load-extension=" + work + "/plugin", "about:blank",
], { stdio: "ignore", env: { ...process.env, TMPDIR: tmp, XDG_CONFIG_HOME: work, XDG_CACHE_HOME: work } });
const exited = once(chrome, "exit");
async function waitFor(fn) {
  for (let i = 0; i < 180; i++) {
    if (chrome.signalCode || chrome.exitCode !== null) throw Error("Chrome exited " + chrome.exitCode);
    const value = await fn();
    if (value) return value;
    await delay(60);
  }
  throw Error("Timed out waiting for " + fn);
}

async function scenario(origin) {
  const username = "C" + crypto.randomUUID().slice(0, 8);
  const password = "Sample_123";
  let token = "";
  async function api(method, path, body) {
    const res = await fetch(origin + "/bookmark/api/" + path, {
      method, body: JSON.stringify(body), headers: { "Content-Type": "application/json", "jwt-token": token },
    });
    const result = await res.json();
    if (result.code !== 1) throw Error(path + " " + result.message);
    return result.data;
  }
  function check(value, label) {
    if (!value) throw Error(label + " " + statusElement.textContent);
  }
  async function settle() {
    await new Promise(resolve => setTimeout(resolve, 180));
    for (let i = 0; busy && i < 100; i++) await new Promise(resolve => setTimeout(resolve, 20));
    check(!busy, "refresh");
    await refreshState();
  }
  const add = (path, name, url = "") => api("PUT", "bookmark", { path, name, type: url ? 0 : 1, url });
  token = await api("PUT", "user", { username, password, email: username + "@test.invalid" });
  await chrome.storage.local.set({ token });
  const parentId = (await chrome.bookmarks.getTree())[0].children[0].id;
  const outside = await chrome.bookmarks.create({ parentId, title: "范围外" });
  for (const mode of ["MERGE", "KEEP_BROWSER", "KEEP_APP"]) {
    const root = await add("", mode);
    const path = "." + root.bookmarkId;
    // Chrome has the same siblings in reverse order. The plugin has to
    // run /apply immediately after merge to align them.
    const appFolder = mode === "MERGE" ? await add(path, "共享") : null;
    await add(appFolder ? path + "." + appFolder.bookmarkId : path, "云端", "https://app.invalid/");
    const local = await chrome.bookmarks.create({ parentId, title: mode });
    const link = await chrome.bookmarks.create({ parentId: local.id, title: "本地", url: "https://local.invalid/" });
    const shared = appFolder && await chrome.bookmarks.create({ parentId: local.id, title: "共享" });
    const cloud = async () => (await api("GET", "bookmark/currentUser"))[path].map(n => n.name).join();
    const browser = async () => (await chrome.bookmarks.getChildren(local.id)).map(n => n.title).join();
    if (mode === "KEEP_BROWSER") {
      await api("POST", "bookmark/sync/merge", {
        pairId: crypto.randomUUID(), profileUuid: crypto.randomUUID(), chromeRootId: "1",
        appRootBookmarkId: root.bookmarkId, chromeTree: [],
      });
    }
    await settle();
    chromeDirectorySelect.value = local.id;
    appDirectorySelect.value = root.bookmarkId;
    if (mode !== "MERGE") setupForm.querySelector('[value="' + mode + '"]').click();
    check(getSelectedSetupMode() === mode, "mode");
    const submit = () => startSyncPair(new Event("submit"));
    await submit();
    if (mode !== "MERGE") {
      check(!previewPanel.hidden && previewDeletedCount.textContent.startsWith("1 项"), "delete count");
      if (mode === "KEEP_BROWSER") check(!previewImpact.hidden && previewImpact.textContent.includes("另外 1 个"), "impact");
      cancelPreview();
      check(await cloud() === "云端" && await browser() === "本地", "cancel");
      await submit();
      if (mode === "KEEP_BROWSER") {
        await add(path, "新增");
        await confirmPreview();
        check(!previewPanel.hidden && previewDeletedCount.textContent.startsWith("2 项") && await cloud() === "云端,新增", "stale");
      }
      await confirmPreview();
    }
    const expected = { MERGE: "共享,本地", KEEP_BROWSER: "本地", KEEP_APP: "云端" }[mode];
    check(currentPairs.length === 1 && currentPairs[0].syncStatus === "ready", mode + " pair");
    check(await browser() === expected && await cloud() === expected, mode + " contents");
    if (shared) check((await chrome.bookmarks.getChildren(shared.id))[0]?.title === "云端", "copied child");
    const pairId = currentPairs[0].pairId;
    async function reconnect() {
      token = await api("POST", "user/login", { str: username, password });
      await chrome.storage.local.set({ token });
      await settle();
      check(currentPairs[0]?.pairId === pairId, "relogin");
      const result = await sendToBackground("syncNow", { pairId });
      check(result.ok && result.pair.syncStatus === "ready", result.message || "syncNow");
    }
    await chrome.storage.local.remove("token");
    if (shared) {
      const edit = (bookmarkId, name, url) => api("POST", "bookmark/updateOne", { bookmarkId, type: 0, name, url });
      const cloudLink = async () => (await api("GET", "bookmark/currentUser"))[path][1];
      const id = (await cloudLink()).bookmarkId;
      await chrome.bookmarks.update(link.id, { title: "离线标题" });
      await edit(id, null, "https://changed.invalid/");
      await reconnect();
      const merged = await cloudLink();
      const [projected] = await chrome.bookmarks.get(link.id);
      check(merged.bookmarkId === id && merged.name === "离线标题" && merged.url === "https://changed.invalid/"
        && projected.title === merged.name && projected.url === merged.url, "different fields");
      await chrome.storage.local.remove("token");
      await chrome.bookmarks.update(link.id, { title: "最后提交" });
      await edit(id, "网页先提交", null);
      await reconnect();
      check((await cloudLink()).name === "最后提交", "same field");
      await chrome.storage.local.remove("token");
      await chrome.bookmarks.move(link.id, { parentId: shared.id });
      await api("POST", "bookmark/batchDelete", { pathList: [], bookmarkIdList: [id] });
      const nestedPath = path + "." + appFolder.bookmarkId;
      const nested = (await api("GET", "bookmark/currentUser"))[nestedPath][0];
      await edit(nested.bookmarkId, "并发编辑", null);
      await chrome.bookmarks.remove((await chrome.bookmarks.getChildren(shared.id)).find(n => n.id !== link.id).id);
      await reconnect();
      check((await chrome.bookmarks.getChildren(shared.id)).length === 0 && await browser() === "共享"
        && await cloud() === "共享" && !(await api("GET", "bookmark/currentUser"))[nestedPath]?.length, "delete wins");
      await fetch(origin + "/drop-next-apply");
      await chrome.bookmarks.create({ parentId: local.id, title: "丢包", url: "https://lost.invalid/" });
      const failed = await sendToBackground("syncNow", { pairId });
      check(!failed.ok && failed.pair?.syncStatus === "retryable" && await cloud() === "共享,丢包", "lost response");
      const created = await cloudLink();
      await edit(created.bookmarkId, "丢包后网页编辑", null);
      await fetch(origin + "/reconnect");
      await chrome.storage.local.remove("token");
    }
    await reconnect();
    check((await sendToBackground("unpairSyncPair", { pairId })).removed, "unpair");
    const remaining = shared ? "共享,丢包后网页编辑" : expected;
    check(await cloud() === remaining && await browser() === remaining, "unpair contents");
    check((await chrome.bookmarks.get(outside.id))[0].title === "范围外", "scope");
  }
}

try {
  const port = await waitFor(async () => (await readFile(profile + "/DevToolsActivePort", "utf8").catch(() => "")).split("\n")[0]);
  const base = "http://127.0.0.1:" + port;
  const extensionId = createHash("sha256").update(work + "/plugin").digest("hex").slice(0, 32)
    .replace(/./g, digit => "abcdefghijklmnop"[parseInt(digit, 16)]);
  const page = "chrome-extension://" + extensionId + "/options/index.html";
  const target = await (await fetch(base + "/json/new?" + page, { method: "PUT" })).json();
  const ws = new WebSocket(target.webSocketDebuggerUrl);
  await once(ws, "open");
  let id = 0;
  async function evaluate(expression) {
    ws.send(JSON.stringify({ id: ++id, method: "Runtime.evaluate", params: { expression, awaitPromise: true, returnByValue: true, timeout: 30000 } }));
    for (;;) {
      const [event] = await once(ws, "message", { signal: AbortSignal.timeout(35000) });
      const response = JSON.parse(event.data);
      if (response.id !== id) continue;
      if (response.error || response.result.exceptionDetails) throw Error(response.error?.message || response.result.exceptionDetails.exception.description);
      return response.result.result.value;
    }
  }
  await waitFor(() => evaluate('typeof refreshState === "function" && !busy'));
  await evaluate("(" + scenario + ")(" + JSON.stringify(origin) + ")");
  ws.close();
  console.log("MV3 extension options in isolated Chrome profile passed");
} finally {
  proxy.close();
  chrome.kill();
  await exited;
}
