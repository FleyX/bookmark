// Run the unchanged Vue entry and router in an isolated Firefox profile.
import { spawn } from "node:child_process";
import { mkdtemp, rm, writeFile } from "node:fs/promises";
import { createServer } from "node:http";
import { resolve } from "node:path";
import { createServer as viteServer } from "../../frontend/node_modules/vite/dist/node/index.js";

async function scenario() {
  const { pinia, replaceSession, waitForNoLogin } = await import("/src/store/index.js");
  const { useTreeDataStore } = await import("/src/store/treeData.js");
  const { default: http } = await import("/src/util/HttpUtil.js");
  await waitForNoLogin();
  const username = "I" + crypto.randomUUID().slice(0, 8);
  await replaceSession(await http.put("/user", null, { username, email: username + "@test.invalid", password: "Sample_123" }));
  const url = location.origin + "/probe";
  const placeholder = "/static/img/default-website-icon.svg";
  const add = () => http.put("/bookmark", null, { name: "测试图标", type: 0, path: "", url });
  const first = await add();
  if (first.icon !== placeholder) throw Error("wrong initial icon");
  const { default: router } = await import("/src/router/index.js");
  await router.replace("/manage/bookmarkTree");
  await import("/src/main.js");
  const store = useTreeDataStore(pinia);
  async function until(check) {
    for (let i = 0; i < 250; i++) {
      if (await check()) return;
      await new Promise(resolve => setTimeout(resolve, 50));
    }
    throw Error("timeout " + check + " " + document.body.innerText.slice(0,200));
  }
  const image = () => document.querySelector(".titleContext img");
  const visible = () => image()?.complete && image().naturalWidth === 32 && image().getBoundingClientRect().width === 16;
  await until(() => visible() && image().getAttribute("src") === placeholder);
  if (store.version !== 1) throw Error("unexpected initial version");
  await fetch("/enable");
  await http.post("/bookmark/updateCurrentUserIcon", null, {});
  await until(async () => (await http.get("/user/version")) === 2);
  await store.treeDataCheck(true);
  await until(() => visible() && image().getAttribute("src").startsWith("/files/public/site-icons/"));
  if (store.cacheWritePending || store.version !== 2 || store.getById(first.bookmarkId).icon !== image().getAttribute("src")) throw Error("snapshot mismatch");
  await add();
  await until(async () => (await http.get("/user/version")) === 4);
  await store.treeDataCheck(true);
  await until(() => {
    const icons = [...document.querySelectorAll(".titleContext img")];
    return icons.length === 2 && icons.every(i => i.complete && i.naturalWidth === 32);
  });
  if (![...document.querySelectorAll(".titleContext img")].every(i => i.src === image().src)) throw Error("cache mismatch");
}

const target = process.argv[2];
if (!/^http:\/\/127\.0\.0\.1:\d+$/.test(target)) throw Error("expected isolated loopback site");
const work = await mkdtemp(resolve(".scratch/temp/firefox-icons-"));
await writeFile(work + "/user.js", 'user_pref("network.proxy.type", 1);\nuser_pref("network.proxy.http", "127.0.0.1");\nuser_pref("network.proxy.http_port", 1);\nuser_pref("network.proxy.share_proxy_settings", true);\nuser_pref("network.proxy.no_proxies_on", "127.0.0.1");');
// Use the actual development proxy rules, pointed at the disposable Go site.
process.env.BACKEND_PORT = new URL(target).port;
const vite = await viteServer({
  root: resolve("frontend"), cacheDir: work + "/vite", envFile: false,
  server: { middlewareMode: true, ws: false, hmr: false },
});
const { promise, resolve: done, reject } = Promise.withResolvers();
let enabled = false, hits = 0;
const server = createServer(async (req, res) => {
  if (req.url === "/") {
    res.setHeader("Content-Type", "text/html; charset=utf-8");
    res.setHeader("Content-Security-Policy", "default-src 'self' 'unsafe-inline' data: blob:");
    res.end(`<div id="app"></div><script type="module">(${scenario})()
      .then(()=>fetch("/ok"),err=>fetch("/error",{method:"POST",body:String(err)+" "+err.stack}));</script>`);
  } else if (req.url === "/probe") {
    res.end(enabled ? '<link rel="apple-touch-icon" href="/touch">' : "<html></html>");
  } else if (req.url === "/favicon.ico") {
    res.writeHead(404).end();
  } else if (req.url === "/enable") {
    enabled = true;
    res.end();
  } else if (req.url === "/touch") {
    hits++;
    res.end(Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=", "base64"));
  } else if (req.url === "/ok" || req.url === "/error") {
    let result = "";
    for await (const chunk of req) result += chunk;
    res.end();
    if (req.url === "/ok" && hits === 1) done();
    else reject(Error(result || "icon fetch count " + hits));
  } else vite.middlewares(req, res);
});
await new Promise(ready => server.listen(0, "127.0.0.1", ready));
const browser = spawn("firefox", ["--headless", "--no-remote", "--profile", work, "http://127.0.0.1:" + server.address().port], { stdio: "ignore" });
browser.on("error", reject);
browser.on("exit", () => reject(Error("Firefox exited")));
const timer = setTimeout(() => reject(Error("Firefox timeout")), 180000);
try {
  await promise;
  console.log("Firefox bookmark tree, 32/16px globe, replacement, version and cache passed");
} finally {
  clearTimeout(timer);
  server.close();
  server.closeAllConnections();
  if (browser.exitCode === null && browser.kill()) await new Promise(resolve => browser.once("exit", resolve));
  await vite.close();
  await rm(work, { recursive: true, force: true });
}
