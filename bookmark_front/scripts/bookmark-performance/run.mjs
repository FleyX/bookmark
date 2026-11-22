import { spawn } from "node:child_process";
import { createReadStream } from "node:fs";
import { mkdtemp, rm, writeFile } from "node:fs/promises";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import { extname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const SCRIPT_DIR = fileURLToPath(new URL(".", import.meta.url));
const FRONTEND_ROOT = resolve(SCRIPT_DIR, "../..");
const MODE = process.argv.includes("--legacy") ? "legacy" : "current";
const outputs = process.argv.flatMap((argument, index, args) => (argument === "--out" && args[index + 1] ? [args[index + 1]] : []));
const OUTPUT_PATH = outputs[0] ? resolve(process.cwd(), outputs[0]) : null;
const BENCHMARK_TIMEOUT_MS = 5 * 60 * 1000;

const mimeTypes = {
  ".html": "text/html; charset=utf-8",
  ".js": "text/javascript; charset=utf-8",
  ".mjs": "text/javascript; charset=utf-8",
};

function resolveRequestPath(urlPath) {
  if (urlPath === "/" || urlPath === "/fixture.html") {
    return join(SCRIPT_DIR, "fixture.html");
  }
  if (urlPath === "/fixture.js") {
    return join(SCRIPT_DIR, "fixture.js");
  }
  if (urlPath === "/localforage.js") {
    return join(FRONTEND_ROOT, "node_modules/localforage/dist/localforage.js");
  }
  if (urlPath === "/vue.js") {
    return join(FRONTEND_ROOT, "node_modules/vue/dist/vue.esm-browser.js");
  }
  if (urlPath === "/src/util/BookmarkSearchUtil.js") {
    return join(FRONTEND_ROOT, "src/util/BookmarkSearchUtil.js");
  }
  return null;
}

const server = createServer((request, response) => {
  const url = new URL(request.url, "http://127.0.0.1");
  const filePath = resolveRequestPath(url.pathname);
  const allowed =
    filePath != null &&
    (filePath.startsWith(SCRIPT_DIR) ||
      filePath.startsWith(`${FRONTEND_ROOT}/node_modules/`) ||
      filePath === join(FRONTEND_ROOT, "src/util/BookmarkSearchUtil.js"));
  if (!allowed) {
    response.writeHead(404);
    response.end("not found");
    return;
  }
  response.writeHead(200, { "Content-Type": mimeTypes[extname(filePath)] || "application/octet-stream", "Cache-Control": "no-store" });
  createReadStream(filePath)
    .on("error", () => {
      if (!response.headersSent) response.writeHead(404);
      response.end("not found");
    })
    .pipe(response);
});

await new Promise((resolveListen) => server.listen(0, "127.0.0.1", resolveListen));
const address = server.address();
const pageUrl = `http://127.0.0.1:${address.port}/`;
const profile = await mkdtemp(join(tmpdir(), "bookmark-perf-firefox-"));
const firefox = spawn("firefox", ["--headless", "--no-remote", "--profile", profile, "--remote-debugging-port", "0", "about:blank"], {
  stdio: ["ignore", "ignore", "pipe"],
});

let stderr = "";
let websocket;
let browserClient;
try {
  const websocketUrl = await new Promise((resolveReady, rejectReady) => {
    const timeout = setTimeout(() => rejectReady(new Error(`Firefox BiDi startup timed out:\n${stderr}`)), 15000);
    firefox.once("error", rejectReady);
    firefox.stderr.on("data", (chunk) => {
      stderr += chunk.toString();
      const match = stderr.match(/WebDriver BiDi listening on (ws:\/\/[^\s]+)/);
      if (match) {
        clearTimeout(timeout);
        resolveReady(match[1]);
      }
    });
  });
  websocket = new WebSocket(`${websocketUrl}/session`);
  await new Promise((resolveOpen, rejectOpen) => {
    websocket.onopen = resolveOpen;
    websocket.onerror = rejectOpen;
  });
  browserClient = createBrowserClient(websocket);
  await browserClient.send("session.new", { capabilities: { alwaysMatch: { browserName: "firefox" } } });
  const { context } = await browserClient.send("browsingContext.create", { type: "tab" });
  await browserClient.send("browsingContext.navigate", { context, url: pageUrl, wait: "complete" });
  await waitForBenchmark(pageUrl, browserClient, context, pageUrl);
  const evaluation = await browserClient.send("script.evaluate", {
    expression: `(async () => JSON.stringify(await window.runBookmarkBenchmark(${JSON.stringify({ mode: MODE })})))()`,
    target: { context },
    awaitPromise: true,
    resultOwnership: "none",
  });
  if (evaluation.type !== "success") {
    throw new Error(JSON.stringify(evaluation));
  }
  const result = JSON.parse(evaluation.result.value);
  const json = `${JSON.stringify(result, null, 2)}\n`;
  if (OUTPUT_PATH) {
    await writeFile(OUTPUT_PATH, json, "utf8");
  }
  process.stdout.write(json);
  await browserClient.send("browser.close", {});
} finally {
  websocket?.close();
  server.close();
  if (!firefox.killed) firefox.kill("SIGTERM");
  await Promise.race([
    new Promise((resolveExit) => firefox.once("exit", resolveExit)),
    new Promise((resolveDelay) => setTimeout(resolveDelay, 3000)),
  ]);
  await rm(profile, { recursive: true, force: true });
}

function createBrowserClient(socket) {
  let requestId = 0;
  const pending = new Map();
  socket.onmessage = (event) => {
    const message = JSON.parse(event.data);
    if (message.id == null || !pending.has(message.id)) return;
    const handlers = pending.get(message.id);
    pending.delete(message.id);
    clearTimeout(handlers.timeout);
    if (message.type === "error") {
      handlers.reject(new Error(`${handlers.method}: ${JSON.stringify(message)}`));
    } else {
      handlers.resolve(message.result);
    }
  };
  return {
    send(method, params = {}) {
      return new Promise((resolveSend, rejectSend) => {
        const id = ++requestId;
        const timeout = setTimeout(() => {
          pending.delete(id);
          rejectSend(new Error(`${method} timed out`));
        }, BENCHMARK_TIMEOUT_MS);
        pending.set(id, { method, timeout, resolve: resolveSend, reject: rejectSend });
        socket.send(JSON.stringify({ id, method, params }));
      });
    },
  };
}

async function waitForBenchmark(pageUrl, client, context, expectedUrl) {
  const deadline = Date.now() + 30000;
  let lastState = null;
  while (Date.now() < deadline) {
    const state = await client.send("script.evaluate", {
      expression:
        "JSON.stringify({ ready: Boolean(window.runBookmarkBenchmark), status: document.getElementById('status')?.textContent, href: location.href })",
      target: { context },
      awaitPromise: false,
      resultOwnership: "none",
    });
    const value = JSON.parse(state.result?.value ?? "null");
    lastState = value;
    if (value?.ready && value.href === expectedUrl) return;
    await new Promise((resolveDelay) => setTimeout(resolveDelay, 100));
  }
  throw new Error(`Benchmark fixture did not become ready: ${pageUrl}\n${JSON.stringify(lastState)}`);
}
