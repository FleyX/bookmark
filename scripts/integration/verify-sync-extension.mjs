import { scenario } from "./sync-extension-scenario.mjs";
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
execFileSync("bash", ["extension/scripts/package-plugin.sh", work + "/plugin.zip", origin]);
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
    ws.send(JSON.stringify({ id: ++id, method: "Runtime.evaluate", params: { expression, awaitPromise: true, returnByValue: true, timeout: 120000 } }));
    for (;;) {
      const [event] = await once(ws, "message", { signal: AbortSignal.timeout(125000) });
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
