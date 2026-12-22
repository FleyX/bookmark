// Real MV3 files, including the original hard-coded 1.4 host. Route HTTPS
// exclusively to a local TLS listener. No forwarding to the public network.
import { scenario } from "./sync-extension-scenario.mjs";
import assert from "node:assert/strict";
import { spawn, execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { once } from "node:events";
import { glob, mkdtemp, readFile, writeFile, rm } from "node:fs/promises";
import { createServer as https } from "node:https";
import { request } from "node:http";
import { resolve } from "node:path";
import { setTimeout as delay } from "node:timers/promises";

const [base, work] = process.argv.slice(2);
assert.match(base, /^http:\/\/127\.0\.0\.1:\d+$/);
assert(resolve(work).startsWith(resolve(".scratch/temp") + "/go-site."));
const [cached] = await Array.fromAsync(glob(process.env.HOME + "/.cache/ms-playwright/chromium-*/chrome-linux*/chrome"));
const version = await (await fetch(base + "/static/version.json")).json();
const cert = work + "/local.crt", key = work + "/local.key";
execFileSync("openssl", ["req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1", "-subj", "/CN=local",
  "-keyout", key, "-out", cert], { stdio: "ignore" });
const hits = new Set();
let dropNext = false, offline = false;
const tls = https({ cert: await readFile(cert), key: await readFile(key) }, (req, res) => {
  if (!req.url.startsWith("/")) return res.destroy();
  if (req.url === "/drop-next-apply") {
    dropNext = true;
    return res.end();
  }
  if (req.url === "/reconnect") {
    offline = false;
    return res.end();
  }
  if (offline && req.url.startsWith("/bookmark/api/bookmark/sync/")) return res.destroy();
  const upstream = request(base + req.url, { method: req.method, headers: req.headers }, response => {
    if (dropNext && req.url === "/bookmark/api/bookmark/sync/apply") {
      dropNext = false;
      offline = true;
      response.resume();
      return res.destroy();
    }
    if (response.statusCode === 200) hits.add(req.url.split("?")[0]);
    res.writeHead(response.statusCode, response.headers);
    response.pipe(res);
  });
  upstream.on("error", () => res.destroy());
  req.pipe(upstream);
});
tls.listen(0, "127.0.0.1");
await once(tls, "listening");
const local = "127.0.0.1:" + tls.address().port;

async function manageFolder(tree) {
  const click = async selector => {
    const element = "document.querySelector(" + JSON.stringify(selector) + ")";
    await tree.wait("!!" + element);
    await tree.evalJS(element + ".click()");
  };
  const save = async title => {
    await tree.wait(`!!document.querySelector('.ant-modal input[placeholder="名称"]')`);
    await tree.evalJS(`var nameInput = document.querySelector('.ant-modal input[placeholder="名称"]');
      nameInput.value = ${JSON.stringify(title)};
      nameInput.dispatchEvent(new Event("input", {bubbles:true}))`);
    await click(".ant-modal .btns button");
    await tree.wait(`!!document.querySelector('.titleContext[title="${title}"]') && !document.querySelector(".ant-modal input")`);
  };
  await click(".actions .anticon-plus");
  await click('.ant-modal input[value="folder"]');
  await save("临时目录");
  await click('.titleContext[title="临时目录"]');
  await click(".actions .anticon-edit");
  await save("编辑目录");
  if (!(await tree.evalJS('!!document.querySelector(".actions .anticon-delete")'))) {
    await click('.titleContext[title="编辑目录"]');
  }
  await click(".actions .anticon-delete");
  await click(".ant-popconfirm .ant-btn-primary");
  await tree.wait('!document.body.innerText.includes("编辑目录")');
}

async function run(legacy) {
  hits.clear();
  const origin = legacy ? "https://bm.fleyx.com" : "https://binary.example.org:9443";
  const root = await mkdtemp(work + "/client-");
  const plugin = root + "/plugin", profile = root + "/profile";
  if (legacy) {
    const archive = execFileSync("git", ["archive", "1.4:浏览器插件/bookmarkBrowserPlugin", "--prefix=plugin/"]);
    execFileSync("tar", ["-xf", "-", "-C", root], { input: archive });
  } else {
    const zip = await fetch(base + "/static/bookmarkBrowserPlugin.zip", { redirect: "error" });
    assert.equal(zip.status, 200);
    await writeFile(root + "/plugin.zip", new Uint8Array(await zip.arrayBuffer()));
    execFileSync("unzip", ["-q", root + "/plugin.zip", "-d", plugin]);
  }
  assert.equal(JSON.parse(await readFile(plugin + "/manifest.json")).version, legacy ? "1.0" : version.pluginVersion);
  const id = createHash("sha256").update(plugin).digest("hex").slice(0, 32)
    .replace(/./g, digit => "abcdefghijklmnop"[parseInt(digit, 16)]);
  const ext = "chrome-extension://" + id;
  const tmp = "/proc/" + process.pid + "/cwd/.scratch/temp/" + work.split("/").at(-1);
  const launch = () => spawn(process.env.CHROME || cached, [
    "--headless=new", "--no-first-run", "--disable-background-networking", "--disable-sync", "--remote-debugging-port=0",
    "--no-proxy-server", "--disable-quic", "--ignore-certificate-errors",
    "--host-resolver-rules=MAP " + new URL(origin).hostname + " " + local + ", EXCLUDE 127.0.0.1, MAP * ~NOTFOUND",
    "--user-data-dir=" + profile, "--disable-extensions-except=" + plugin, "--load-extension=" + plugin, "about:blank",
  ], { stdio: "ignore", env: { ...process.env, TMPDIR: tmp, XDG_CONFIG_HOME: work, XDG_CACHE_HOME: work } });
  if (!legacy) {
    const path = plugin + "/manifest.json";
    // Prime only the isolated Chrome profile. No client runs during this
    // initial grant. Load the original ZIP bytes for the actual tests.
    const raw = await readFile(path);
    const manifest = JSON.parse(raw);
    await writeFile(path, JSON.stringify({ name: manifest.name, version: manifest.version,
      manifest_version: 3, permissions: [...manifest.permissions, ...manifest.optional_permissions] }));
    const init = launch();
    const stopped = once(init, "exit");
    await delay(1800);
    init.kill();
    await stopped;
    await rm(profile + "/DevToolsActivePort", { force: true });
    execFileSync("unzip", ["-oq", root + "/plugin.zip", "-d", plugin]);
    assert.deepEqual(await readFile(path), raw);
  }
  const chrome = launch();
  const exited = once(chrome, "exit");
  async function until(label, fn) {
    for (let i = 0; i < 140; i++) {
      if (chrome.exitCode !== null) throw Error("Chrome exited");
      const value = await fn();
      if (value) return value;
      await delay(80);
    }
    throw Error("Timeout: " + label);
  }
  try {
    const port = await until("CDP", async () => (await readFile(profile + "/DevToolsActivePort", "utf8").catch(() => "")).split("\n")[0]);
    const debug = "http://127.0.0.1:" + port;
    const targets = async () => (await fetch(debug + "/json/list")).json();
    const find = prefix => until(prefix, async () => (await targets()).find(t => t.url.startsWith(prefix)));
    async function connect(target) {
      const ws = new WebSocket(target.webSocketDebuggerUrl);
      await once(ws, "open");
      let id = 0;
      async function send(method, params) {
        ws.send(JSON.stringify({ id: ++id, method, params }));
        for (;;) {
          const [event] = await once(ws, "message", { signal: AbortSignal.timeout(45000) });
          const msg = JSON.parse(event.data);
          if (msg.id !== id) continue;
          if (msg.error || msg.result.exceptionDetails) throw Error(msg.error?.message || msg.result.exceptionDetails.text);
          return msg.result;
        }
      }
      const evalJS = async expression => (await send("Runtime.evaluate", { expression, awaitPromise: true, returnByValue: true, userGesture: true })).result.value;
      const wait = expression => until(expression, () => evalJS(expression));
      // A successful click may destroy its own popup before CDP can
      // acknowledge it. Verify the resulting target or request instead.
      const clickAndClose = selector => ws.send(JSON.stringify({ id: ++id, method: "Runtime.evaluate",
        params: { expression: "document.querySelector(" + JSON.stringify(selector) + ").click()", userGesture: true } }));
      return { send, evalJS, wait, clickAndClose };
    }
    const open = async url => connect(await (await fetch(debug + "/json/new?" + encodeURIComponent(url), { method: "PUT" })).json());
    const worker = await connect(await find(ext + "/background.js"));
    await worker.wait('typeof globalThis.chrome?.runtime?.getManifest === "function" && !!chrome.action');
    if (!legacy) assert(await worker.evalJS('chrome.runtime.getManifest().optional_permissions.includes("bookmarks") && chrome.permissions.contains({permissions:["bookmarks"]})'));
    const showPopup = async () => {
      await worker.evalJS("chrome.action.openPopup()");
      return connect(await find(ext + "/popup/index.html"));
    };
    const popup = await showPopup();
    await popup.wait('document.querySelector("#login")?.offsetWidth > 0');
    const loginUrl = await popup.evalJS('document.querySelector("#login").href');
    assert.equal(loginUrl, origin + "/manage/sso/auth");
    assert.equal(await popup.evalJS('document.querySelector("#newestVersion").href'), origin + "/static/bookmarkBrowserPlugin.zip");
    if (legacy) await popup.wait('document.querySelector("#newestVersion").innerText === ' + JSON.stringify(version.pluginVersion));
    else await until("static version", () => hits.has("/static/version.json"));
    const web = await open(loginUrl);
    await web.wait('!!document.querySelector("input[type=password]")');
    await web.evalJS('document.querySelectorAll("input:not([type=checkbox])").forEach((el,i)=>{el.value=i?' +
      JSON.stringify(process.env.INITIAL_ADMIN_PASSWORD) + ':"admin";el.dispatchEvent(new Event("input",{bubbles:true}))})');
    await web.evalJS('document.querySelector(".btns button").click()');
    await web.wait('document.body.innerText.includes("登录成功")');
    const logged = await showPopup();
    await logged.wait('document.querySelector("#' + (legacy ? "action" : "logout") + '")?.offsetWidth > 0');
    console.log(legacy ? "1.0" : version.pluginVersion, "popup, version and SSO passed");

    // CDP cannot drive native menus in headless mode. Invoke the registered
    // function object in the live worker, leaving both bundles untouched.
    const title = legacy ? "旧版收藏" : "新版收藏";
    const page = await open(origin + "/public/about");
    await page.wait('document.readyState==="complete" && document.body.innerText.length > 10');
    await page.evalJS("document.title=" + JSON.stringify(title));
    const proto = (await worker.send("Runtime.evaluate", { expression: "Object.getPrototypeOf(async function(){})" })).result.objectId;
    const functions = (await worker.send("Runtime.queryObjects", { prototypeObjectId: proto })).objects.objectId;
    const click = await worker.send("Runtime.callFunctionOn", {
      objectId: functions, awaitPromise: true, returnByValue: true,
      functionDeclaration: `async function() {
        const handler = this.find(f => typeof f === "function" && f.toString().includes("async function (info, tab)"));
        if (!handler || !chrome.contextMenus.onClicked.hasListener(handler)) return false;
        const tab = (await chrome.tabs.query({})).find(t => t.active && t.id >= 0);
        await handler({menuItemId:"addBookmark"}, {...tab, title:${JSON.stringify(title)},url:${JSON.stringify(base + "/public/about?client=" + (legacy ? "old" : "new"))}});
        return true;
      }`,
    });
    assert.equal(click.result.value, true);
    if (legacy) {
      await page.wait('document.querySelector("iframe")?.contentDocument?.querySelector("input")?.value === "旧版收藏"');
      await page.wait('document.querySelector("iframe").contentDocument.querySelector(".action .ant-btn-primary")?.disabled === false');
      await page.evalJS('document.querySelector("iframe").contentDocument.querySelector(".action .ant-btn-primary").click()');
      await page.wait('!document.querySelector("iframe")');
      assert(hits.has("/noHead/addBookmark"));
    } else {
      const draft = await connect(await find(ext + "/bookmark/index.html"));
      await draft.wait('document.querySelector("#bookmarkName")?.value==="新版收藏" && !document.querySelector("#save").disabled');
      draft.clickAndClose("#save");
    }
    await until("save", () => hits.has("/bookmark/api/bookmark"));
    const tree = await open(origin + "/manage/bookmarkTree");
    const visible = 'document.body?.innerText.includes(' + JSON.stringify(title) + ')';
    await tree.wait(visible);
    if (!legacy) await manageFolder(tree);
    const previous = await tree.evalJS("performance.timeOrigin");
    await tree.send("Page.reload", {});
    await tree.wait("performance.timeOrigin !== " + previous);
    await tree.wait(visible);
    if (legacy) {
      const tab = await open(ext + "/tab/index.html");
      await tab.wait('location.href === ' + JSON.stringify(origin + "/"));
    } else {
      const users = await open(origin + "/admin/user");
      await users.wait('document.querySelector(".tableWrap")?.innerText.includes("admin")');
      await users.wait('document.body.innerText.includes("共 1 条")');
      await users.evalJS('document.querySelector(".actionLink").click()');
      await users.wait('document.querySelector(".ant-drawer")?.innerText.includes("admin@example.com")');
      assert(await users.evalJS('!document.body.innerText.includes("Invalid Date") && /20[0-9]{2}-[0-9]{2}-[0-9]{2}/.test(document.querySelector(".ant-drawer").innerText)'));
      console.log("Web folder management, reload, user count and dates passed");
      const panelPopup = await showPopup();
      await panelPopup.wait('document.querySelector("#openSidePanel")?.disabled === false');
      panelPopup.clickAndClose("#openSidePanel");
      const side = await connect(await find(ext + "/side-panel/index.html"));
      await side.wait('document.querySelector("#tree")?.innerText.includes("新版收藏")');
      await side.evalJS('const input=document.querySelector("#search-input");input.value="xbsc";input.dispatchEvent(new Event("input"))');
      await side.wait('document.querySelector("#search-results .bookmark-link")?.innerText.includes("新版收藏")');
      await side.evalJS('document.querySelector("#search-results .bookmark-link").click()');
      await find(base + "/public/about?client=new");
      console.log("Side panel search and open passed");
      const ops = await open(origin + "/admin/bookmarkOps");
      for (const [label, result] of [["检查问题书签", "未发现问题书签"], ["开始全量重建", "重建完成"], ["提交全量更新", "任务已提交"]]) {
        const button = '[...document.querySelectorAll("button")].find(b=>b.innerText.includes("' + label + '"))';
        await ops.wait("!!" + button);
        await ops.evalJS(button + ".click()");
        await ops.wait('document.body.innerText.includes("' + result + '")');
      }
      console.log("Admin checks, rebuild and icon submission passed");
      const options = await open(ext + "/options/index.html");
      await options.wait('typeof refreshState === "function" && !busy');
      await options.evalJS("(" + scenario + ")(" + JSON.stringify(origin) + ")");
      console.log("Downloaded extension sync passed");
    }
    console.log(title, "save and web readback passed", legacy ? "" : "with side panel and admin operations");
  } finally {
    chrome.kill();
    await exited;
  }
}
try {
  await run(true);
  await run(false);
} finally {
  tls.close();
  tls.closeAllConnections();
}
