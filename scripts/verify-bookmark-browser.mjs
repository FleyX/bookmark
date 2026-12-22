// Load the actual web stores in Firefox. Only the entry page and loopback
// target differ from pnpm dev. No fake HTTP, storage, or Pinia implementation.
import { spawn } from "node:child_process";
import { mkdtemp, readFile, rm } from "node:fs/promises";
import { createServer } from "node:http";
import { resolve } from "node:path";
import { createServer as viteServer } from "../bookmark_front/node_modules/vite/dist/node/index.js";
import { roundtrip } from "./verify-bookmark-roundtrip.mjs";

async function scenario(java) {
  const { pinia, loginInit, replaceSession, waitForNoLogin } = await import("/src/store/index.js");
  const { useTreeDataStore } = await import("/src/store/treeData.js");
  const { createBookmarkSearchCache } = await import("/src/util/BookmarkSearchUtil.js");
  const { default: http } = await import("/src/util/HttpUtil.js");
  await waitForNoLogin();
  const username = "B" + crypto.randomUUID().slice(0, 8);
  await replaceSession(await http.put("/user", null, { username, email: username + "@test.invalid", password: "Sample_123" }));
  await loginInit();
  const store = useTreeDataStore(pinia);
  const cache = createBookmarkSearchCache();
  function check(query, ...expected) {
    const ids = cache.search(store.totalTreeData, store.localChangeSequence, query).map((n) => n.bookmarkId);
    const side = searchSidePanelBookmarks(createSidePanelBookmarkSearchIndex(store.totalTreeData), query);
    if (side.map((n) => n.bookmarkId).join() !== ids.join()) throw Error("Side panel mismatch: " + query);
    if (ids.join() !== expected.map((n) => n.bookmarkId).join()) throw Error("Wrong hits/order: " + query + " " + ids);
  }
  const add = (name, url = "", path = "") => http.put("/bookmark", null, { name, type: url ? 0 : 1, path, url });
  const base = "https://example.invalid/";
  const folder = await add("原目录");
  const path = "." + folder.bookmarkId;
  const target = await add("目标目录");
  const url = await add("链接", base + "a".repeat(60) + "/tail/xiangmu", path);
  const pinyin = await add("项目标题", base);
  const partial = await add("xiangmu title", base);
  const exact = await add("xiangmu", base);
  const poly = await add("重庆银行音乐");
  const expected = java ? "chongqingyinhangyinyue||cqyhyy" : "zhongqingyinxingyinle||zqyxyl";
  if (poly.searchKey !== "重庆银行音乐||" + expected) throw Error(poly.searchKey);
  await store.treeDataCheck(true);
  check("xiangmu", exact, partial, pinyin, url);
  check("xmbt", pinyin);
  check("项目标题", pinyin);
  check("原目录 tail 链接", url);
  const edit = async (node, name) =>
    store.editNode(await http.post("/bookmark/updateOne", { detail: true }, { bookmarkId: node.bookmarkId, type: node.type, name, url: null }));
  await edit(folder, "新目录");
  await edit(url, "学习资料");
  check("原目录");
  check("链接");
  check("新目录 xxzl tail", url);
  check("xuexiziliao", url);
  await http.post("/bookmark/moveNode", null, { bookmarkId: folder.bookmarkId, sourcePath: "", targetPath: "." + target.bookmarkId, sort: -1 });
  await store.refresh();
  check("目标目录 新目录 xxzl tail", url);
  if (store.version !== 10 || store.cacheWritePending) throw Error("Missing persistent snapshot");
  // A same-version login must restore the IndexedDB snapshot without refetch.
  const reads = () => performance.getEntriesByType("resource").filter((r) => r.name.endsWith("/currentUser/snapshot")).length;
  const before = reads();
  store.resetSession();
  await loginInit();
  if (!before || reads() !== before) throw Error("Snapshot cache miss");
  check("目标目录 新目录 xxzl tail", url);
  const tab = document.createElement("iframe");
  tab.src = "/reader";
  await new Promise((resolve) => {
    tab.onload = resolve;
    document.body.append(tab);
  });
  const peer = await tab.contentWindow.ready;
  if (peer.version !== 10) throw Error("Reader failed to restore shared snapshot");
  await http.post("/bookmark/batchDelete", null, { pathList: ["." + target.bookmarkId], bookmarkIdList: [] });
  await store.treeDataCheck(true);
  for (let i = 0; i < 100 && peer.version !== 11; i++) await new Promise((resolve) => setTimeout(resolve, 50));
  if (peer.version !== 11 || peer.getById(url.bookmarkId)) throw Error("Reader did not adopt deletion");
  check("xxzl");
  check("xiangmu", exact, partial, pinyin);
  return expected;
}

const verify = process.argv.includes("--roundtrip") ? roundtrip : scenario;
const target = process.argv[2];
if (!/^http:\/\/127\.0\.0\.1:\d+$/.test(target)) throw Error("expected isolated loopback site");
const sidePanel = await readFile("浏览器插件/bookmarkBrowserPlugin/side-panel/search.js", "utf8");
const work = await mkdtemp(resolve(".scratch/temp/firefox-tree-"));
const vite = await viteServer({
  root: resolve("bookmark_front"),
  cacheDir: work + "/vite",
  envFile: false,
  server: { middlewareMode: true, ws: false, hmr: false, proxy: { "/bookmark/api": { target, changeOrigin: true } } },
});
const { promise, resolve: done, reject } = Promise.withResolvers();
const server = createServer(async (req, res) => {
  if (req.url === "/reader") {
    res.setHeader("Content-Type", "text/html; charset=utf-8");
    res.end(`<script>window.ready=(async()=>{
      const {loginInit,pinia}=await import("/src/store/index.js");
      const {useTreeDataStore}=await import("/src/store/treeData.js");
      await loginInit();
      return useTreeDataStore(pinia);
    })()</script>`);
  } else if (req.url === "/") {
    res.setHeader("Content-Type", "text/html; charset=utf-8");
    res.end(`<script>${sidePanel}</script><script type="module">(${verify})(${process.argv.includes("--java")})
     .then(value=>fetch("/ok",{method:"POST",body:value}),err=>fetch("/error",{method:"POST",body:String(err)+" "+err.stack}));</script>`);
  } else if (req.url === "/ok" || req.url === "/error") {
    let result = "";
    for await (const chunk of req) result += chunk;
    res.end();
    if (req.url === "/ok") done(result);
    else reject(Error(result));
  } else vite.middlewares(req, res);
});
await new Promise((ready) => server.listen(0, "127.0.0.1", ready));
const browser = spawn("firefox", ["--headless", "--no-remote", "--profile", work, "http://127.0.0.1:" + server.address().port], { stdio: "ignore" });
browser.on("error", reject);
browser.on("exit", () => reject(Error("Firefox exited")));
const timer = setTimeout(() => reject(Error("Firefox timeout")), 60000);
try {
  const result = await promise;
  console.log(verify === roundtrip ? result : "Firefox search and cache passed. 重庆银行音乐: " + result);
} finally {
  clearTimeout(timer);
  server.close();
  server.closeAllConnections();
  if (browser.exitCode === null && browser.kill()) await new Promise((resolve) => browser.once("exit", resolve));
  await vite.close();
  await rm(work, { recursive: true, force: true });
}
