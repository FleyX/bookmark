// Only emit method, route and business status. Never log tokens, query strings or data.
import assert from "node:assert/strict";
import { createServer, request } from "node:http";

const origin = process.argv[2];
assert.match(origin, /^http:\/\/127\.0\.0\.1:\d+$/);
const seen = new Set();
const server = createServer((req, res) => {
  if (!req.url.startsWith("/")) return res.destroy();
  const upstream = request(origin + req.url, { method: req.method, headers: req.headers }, response => {
    if (response.statusCode === 200 && req.url.startsWith("/bookmark/api/") && !["OPTIONS", "HEAD"].includes(req.method)) {
      const chunks = [];
      response.on("data", data => chunks.push(data));
      response.on("end", () => {
        const route = req.url.split("?")[0].slice("/bookmark/api".length);
        const { code } = JSON.parse(Buffer.concat(chunks));
        seen.add(JSON.stringify([req.method + " " + route, code]));
      });
    }
    res.writeHead(response.statusCode, response.headers);
    response.pipe(res);
  });
  upstream.on("error", () => res.destroy());
  req.pipe(upstream);
});
server.listen(0, "127.0.0.1", () => console.log("http://127.0.0.1:" + server.address().port));
process.on("SIGTERM", () => {
  server.close(() => console.log(JSON.stringify([...seen].map(value => JSON.parse(value)))));
  server.closeAllConnections();
});
