// Run against an isolated Java 1.6.0 or Go site. Uses disposable accounts.
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { mkdtemp, readFile, rm } from "node:fs/promises";
import { DatabaseSync } from "node:sqlite";
import { setTimeout as delay } from "node:timers/promises";

const origin = process.argv[2];
if (!/^http:\/\/127\.0\.0\.1:\d+$/.test(origin)) throw Error("expected isolated loopback site");
async function request(method, path, token, body, message = null) {
  const form = body instanceof FormData;
  const res = await fetch(origin + "/bookmark/api" + path, {
    method,
    redirect: "error",
    signal: AbortSignal.timeout(15000),
    headers: { "jwt-token": token, ...(form ? {} : { "Content-Type": "application/json" }) },
    body: form ? body : JSON.stringify(body),
  });
  assert.equal(res.status, 200);
  const result = await res.json();
  assert.deepEqual(result, { code: message ? (token ? 0 : -1) : 1, data: message ? null : result.data, message }, path);
  return result.data;
}
function register() {
  const username = "E" + randomUUID().slice(0, 8);
  return request("PUT", "/user", "", { username, email: username + "@test.invalid", password: "Sample_123" });
}
const token = await register();
const other = await register();
const get = (path, key = token) => request("GET", path, key);
const snapshot = (key) => get("/bookmark/currentUser/snapshot", key);
const pins = (key) => get("/home/pin", key);
const popular = (key) => get("/bookmark/user/popular", key);
const pin = (bookmarkId, message, key = token) =>
  request("PUT", "/home/pin", key, { bookmarkId, userId: 999, sort: 99, id: 100 }, message);
const unpin = (id, key = token) => request("DELETE", "/home/pin?id=" + id, key);
const post = (action, body, key = token) => request("POST", "/bookmark/" + action, key, body);
const upload = (text, path = "", filename = "browser.html", message = null, key = token) => {
  const form = new FormData();
  form.set("file", new Blob([text]), filename);
  form.set("path", path);
  return request("POST", "/bookmark/uploadBookmarkFile", key, form, message);
};
assert.deepEqual(await pins(""), []);
assert.deepEqual(await pins(), []);
assert.deepEqual(await popular(), []);
await pin(1, "您尚未登录", "");
const source =
  '<DL><p><DT><H3>资料</H3><DD>描述<DL><p><DT><H3>学习</H3><DL><DT><A HREF="https://example.invalid/?a&amp;b">项目标题</A><DT><HR></DL><p><DT><A HREF="u">  🐋 &amp;  </A><DT><A HREF="u">  🐋 &amp;  </A></DL></DL>';
assert.equal(await upload(source), null);
const { userId, treeData: tree } = await snapshot();
const folder = tree[""][0];
const path = "." + folder.bookmarkId;
const [child, a, b] = tree[path];
const nested = path + "." + child.bookmarkId;
const [link] = tree[nested];
assert.deepEqual(
  [folder.name, child.name, a.name, b.name, link.name, link.url],
  ["资料", "学习", "  🐋 &  ", "  🐋 &  ", "项目标题", "https://example.invalid/?a&b"],
);
assert.match(link.searchKey, /xiangmubiaoti\|\|xmbt/);
await upload(source);
assert.deepEqual((await snapshot()).treeData, tree);
const before = await snapshot();
await upload("", "", "x.html", "书签文件为空");
await upload(new Uint8Array([255]), "", "x.html", "请使用 UTF-8 编码的书签文件");
await upload(source.slice(0, -5), "", "x.html", "书签文件不完整或格式错误，请重新从浏览器导出 HTML 文件");
await upload("bad", "", "x.db3", "服务器异常");
await upload(source, path, "x.html", "目录已变更，请刷新后重试", other);
assert.deepEqual(await snapshot(), before);
assert.deepEqual((await snapshot(other)).treeData, {});
const dir = await mkdtemp(".scratch/temp/oneenv-");
try {
  const db = new DatabaseSync(dir + "/one.db3");
  db.exec(`CREATE TABLE on_categorys(id INTEGER PRIMARY KEY,name TEXT,add_time INTEGER);
    CREATE TABLE on_links(fid INTEGER,title TEXT,url TEXT,add_time INTEGER);
    INSERT INTO on_categorys VALUES(9,'开发',123),(12,'空',0);
    INSERT INTO on_links VALUES(9,'学习资料','https://example.invalid/book',456),(9,'查找','u',0);`);
  db.close();
  const file = await readFile(dir + "/one.db3");
  await upload(file, path, "one.DB3");
  const { treeData } = await snapshot();
  assert.deepEqual(
    treeData[path].map((n) => n.name),
    ["学习", a.name, b.name, "开发", "空"],
  );
  const entries = treeData[path + "." + treeData[path][3].bookmarkId];
  assert.deepEqual(
    entries.map((n) => [n.name, n.url, n.sort]),
    [
      ["学习资料", "https://example.invalid/book", 0],
      ["查找", "u", 1],
    ],
  );
  assert.match(entries[0].searchKey, /xuexiziliao\|\|xxzl/);
  await upload(file, path, "one.db3");
  assert.deepEqual((await snapshot()).treeData, treeData);
} finally {
  await rm(dir, { recursive: true, force: true });
}
await pin(folder.bookmarkId, "书签不存在或无法固定");
await pin(a.bookmarkId, "书签不存在或无法固定", other);
const p = await pin(a.bookmarkId);
assert.match(p.createDate, /^\d{13}$/);
assert.deepEqual(p, { id: p.id, userId, bookmarkId: a.bookmarkId, sort: 1, createDate: p.createDate });
await pin(a.bookmarkId, "书签已固定");
assert.equal(await unpin(p.id, other), null);
assert.deepEqual((await pins())[0], { id: p.id, bookmarkId: a.bookmarkId, name: a.name, url: a.url, icon: a.icon });
assert.equal(await unpin(p.id), null);
assert.ok((await pins()).every((n) => n.id === null));
const version = (await snapshot()).version;
for (const n of [link, b, b]) assert.equal(await post("visitNum?id=" + n.bookmarkId), null);
for (let i = 0; i < 4; i++) await post("visitNum?id=" + a.bookmarkId, undefined, other);
for (let i = 0; i < 100; i++) {
  const [first, second] = await popular();
  if (first.bookmarkId === b.bookmarkId && second.bookmarkId === link.bookmarkId) break;
  await delay(100);
}
const ranked = await popular();
assert.deepEqual(ranked[0], { ...b, type: null, path: null, sort: null, searchKey: "", visitNum: 0 });
assert.equal(ranked[1].bookmarkId, link.bookmarkId);
assert.equal((await snapshot()).version, version);
assert.deepEqual(await popular(other), []);
await pin(link.bookmarkId);
await pin(a.bookmarkId);
await post("moveNode", { bookmarkId: child.bookmarkId, sourcePath: path, targetPath: "", sort: -1 });
assert.deepEqual(
  (await pins()).slice(0, 2).map((n) => n.bookmarkId),
  [link.bookmarkId, a.bookmarkId],
);
await post("batchDelete", { bookmarkIdList: [a.bookmarkId], pathList: ["." + child.bookmarkId] });
assert.ok((await pins()).every((n) => n.id === null && ![link.bookmarkId, a.bookmarkId].includes(n.bookmarkId)));
await upload("<dl>" + Array.from({ length: 21 }, (_, i) => '<dt><a href="u">' + i + "</a>").join("") + "</dl>");
const links = (await snapshot()).treeData[""].filter((n) => n.type === 0);
assert.equal((await pins()).length, 19);
assert.equal((await popular()).length, 10);
for (const n of links.slice(0, 20)) await pin(n.bookmarkId);
await pin(links[20].bookmarkId, "最多固定20个书签");
assert.deepEqual(
  (await pins()).map((n) => n.bookmarkId),
  links.slice(0, 20).map((n) => n.bookmarkId),
);
console.log("HTML, OneEnv, Pin and visits passed");
