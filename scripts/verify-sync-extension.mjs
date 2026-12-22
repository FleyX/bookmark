// Chrome for Testing with an isolated profile and the packaged MV3 extension.
// Only the disposable manifest pre-grants the optional bookmarks permission.
import { createHash } from "node:crypto";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { readFile, writeFile, glob, mkdtemp } from "node:fs/promises";
import { setTimeout as delay } from "node:timers/promises";
import { resolve } from "node:path";

const [origin, work] = process.argv.slice(2);
if (!/^http:\/\/127\.0\.0\.1:\d+$/.test(origin) || !resolve(work).startsWith(resolve(".scratch/temp") + "/pairing.")) throw Error("expected isolated test");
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
    // A shared folder with an app-only child and a browser-only sibling
    // exercises both copy directions without requesting incremental /apply.
    const appFolder = mode === "MERGE" ? await add(path, "共享") : null;
    await add(appFolder ? path + "." + appFolder.bookmarkId : path, "云端", "https://app.invalid/");
    const local = await chrome.bookmarks.create({ parentId, title: mode });
    const shared = appFolder && await chrome.bookmarks.create({ parentId: local.id, title: "共享" });
    await chrome.bookmarks.create({ parentId: local.id, title: "本地", url: "https://local.invalid/" });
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
    await chrome.storage.local.remove("token");
    token = await api("POST", "user/login", { str: username, password });
    await chrome.storage.local.set({ token });
    await settle();
    check(currentPairs[0]?.pairId === pairId, "relogin");
    check((await sendToBackground("unpairSyncPair", { pairId })).removed, "unpair");
    check(await cloud() === expected && await browser() === expected, "unpair contents");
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
  chrome.kill();
  await exited;
}
