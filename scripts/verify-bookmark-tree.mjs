// Run against disposable 1.6.0 and Go sites with the same HTTP assertions.
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";

const origin = process.argv[2];
if (!/^http:\/\/127\.0\.0\.1:\d+$/.test(origin)) throw Error("expected isolated loopback site");

async function request(method, path, body, token = "", message = null) {
  const response = await fetch(origin + "/bookmark/api" + path, {
    method,
    headers: { "jwt-token": token, "Content-Type": "application/json" },
    body: JSON.stringify(body),
    redirect: "error",
    signal: AbortSignal.timeout(15000),
  });
  assert.equal(response.status, 200);
  const result = await response.json();
  assert.deepEqual(result, { code: message ? (token ? 0 : -1) : 1, data: message ? null : result.data, message }, path);
  return result.data;
}
async function register() {
  const username = "T" + randomUUID().slice(0, 8);
  return request("PUT", "/user", { username, email: username + "@test.invalid", password: "Sample_123" });
}
const token = await register();
const other = await register();
const get = (path, key = token) => request("GET", path, undefined, key);
const snapshot = (key) => get("/bookmark/currentUser/snapshot", key);
const post = (action, body, message) => request("POST", "/bookmark/" + action, body, token, message);
const add = (path, name, type = 1, url = "", key = token) => request("PUT", "/bookmark", { path, name, type, url, userId: 999, sort: 123 }, key);
const move = (bookmarkId, sourcePath, targetPath, sort, message) => post("moveNode", { bookmarkId, sourcePath, targetPath, sort }, message);

await request("GET", "/bookmark/currentUser", undefined, "", "您尚未登录");
const { userId } = await get("/user/currentUserInfo");
assert.deepEqual(await snapshot(), { userId, version: 0, treeData: {} });
assert.deepEqual(await get("/bookmark/currentUser/path"), []);
const root = await add("", "项目标题");
assert.match(root.addTime, /^\d{13}$/);
assert.deepEqual(root, {
  bookmarkId: root.bookmarkId,
  userId,
  path: "",
  type: 1,
  name: "项目标题",
  url: "",
  icon: "",
  iconUrl: null,
  children: null,
  visitNum: 0,
  sort: 1,
  addTime: root.addTime,
  createTime: root.addTime,
  searchKey: "项目标题||xiangmubiaoti||xmbt",
});
const listed = { ...root, userId: null, addTime: null, createTime: null };
assert.deepEqual(await get("/bookmark/currentUser/path?path="), [{ ...listed, searchKey: "" }]);
assert.deepEqual(await get("/bookmark/currentUser"), { "": [listed] });
const a = "." + root.bookmarkId;
const sub = await add(a, "学习资料");
const b = a + "." + sub.bookmarkId;
const url = "https://example.invalid/" + "a".repeat(60) + "/tail";
const link = await add(b, "GitHub API 2.0 中文测试!", 0, url);
assert.equal(link.searchKey, "github api 2.0 中文测试!||GitHubAPI2.0zhongwenceshi!||G.0zwcs!||" + url.slice(0, 50));
const target = await add("", "目标");
const dest = "." + target.bookmarkId;
const second = await add(dest, "第二个", 0, url);
const first = await add(dest, "第一个", 0, url);
assert.equal(await move(first.bookmarkId, dest, dest, second.sort), null);
assert.equal(await move(root.bookmarkId, "", dest, 2), null);
const moved = dest + b;
const before = await snapshot();
assert.equal(before.version, 8);
assert.equal(await get("/user/version"), before.version);
assert.deepEqual(before.treeData, await get("/bookmark/currentUser"));
assert.deepEqual(
  before.treeData[dest].map((n) => [n.bookmarkId, n.sort]),
  [
    [first.bookmarkId, 1],
    [root.bookmarkId, 2],
    [second.bookmarkId, 3],
  ],
);
assert.equal(before.treeData[moved][0].bookmarkId, link.bookmarkId);
assert.equal(before.treeData[moved][0].path, moved);
assert.equal(before.treeData[moved][0].searchKey, link.searchKey);
assert.equal(before.treeData[b], undefined);

const foreign = await add("", "其他", 1, "", other);
const foreignLink = await add("", "其他", 0, url, other);
const theirs = await snapshot(other);
const stale = "书签已变更，请刷新后重试";
const staleFolder = "目录已变更，请刷新后重试";
for (const path of [dest, moved]) await move(target.bookmarkId, "", path, -1, "不能移动到自身或子目录");
await move(root.bookmarkId, "", "", 1, stale);
await move(root.bookmarkId, dest, "", -2, "排序位置无效");
await move(foreign.bookmarkId, "", dest, 1, stale);
await move(root.bookmarkId, dest, "." + foreign.bookmarkId, -1, staleFolder);
for (const path of [a, "." + foreign.bookmarkId, moved + "." + link.bookmarkId, ".99999999", ".01", ".%"]) {
  await request("PUT", "/bookmark", { name: "失败", type: 1, path }, token, [".01", ".%"].includes(path) ? "目录路径无效" : staleFolder);
}
await post("updateOne", { bookmarkId: foreign.bookmarkId, type: 1, name: "失败" }, stale);
await post("updateOne", { bookmarkId: root.bookmarkId, type: 0, name: "失败" }, stale);
await post("batchDelete", { pathList: [dest, a], bookmarkIdList: [link.bookmarkId] }, staleFolder);
await post("batchDelete", { pathList: [dest], bookmarkIdList: [first.bookmarkId, foreignLink.bookmarkId] }, stale);
await post("batchDelete", { pathList: [], bookmarkIdList: [root.bookmarkId] }, stale);
assert.deepEqual(await snapshot(), before);
assert.deepEqual(await snapshot(other), theirs);

const placeholder = process.argv.includes("--java") ? "" : "/static/img/default-website-icon.svg";
const edit = { bookmarkId: link.bookmarkId, type: 0 };
assert.equal(await post("updateOne", { ...edit, name: null, url: url + "2" }), placeholder);
const updated = await post("updateOne?detail=true", { ...edit, name: "学习资料", url: null });
assert.deepEqual(updated, {
  bookmarkId: link.bookmarkId,
  name: "学习资料",
  url: url + "2",
  icon: placeholder,
  searchKey: "学习资料||xuexiziliao||xxzl||" + url.slice(0, 50),
});
assert.equal((await snapshot()).treeData[moved][0].searchKey, updated.searchKey);
assert.equal(await move(first.bookmarkId, dest, "", -1), null);
assert.equal((await snapshot()).treeData[""][1].sort, target.sort + 1);
assert.equal(await post("batchDelete", { pathList: [dest, moved], bookmarkIdList: [first.bookmarkId] }), null);
assert.deepEqual(await snapshot(), { userId, version: 12, treeData: {} });
assert.deepEqual(await snapshot(other), theirs);
console.log("Tree contract, ownership, version, edit and subtree checks passed");

if (process.argv.includes("--java")) process.exit(0);

// A version increment must never be visible with the previous tree or vice versa.
const count = 32;
await Promise.all([
  ...Array.from({ length: count }, (_, i) => add("", "目录" + i)),
  ...Array.from({ length: 4 }, async () => {
    for (let i = 0; i < 10; i++) {
      const { version, treeData } = await snapshot();
      assert.equal(version - 12, treeData[""]?.length ?? 0);
    }
  }),
]);
const tree = (await snapshot()).treeData;
assert.deepEqual(
  tree[""].map((n) => n.sort),
  Array.from({ length: count }, (_, i) => i + 1),
);
const left = "." + tree[""][0].bookmarkId;
const right = "." + tree[""][1].bookmarkId;
const node = await add(left, "标题", 0, url);
await Promise.all([
  post("updateOne", { bookmarkId: node.bookmarkId, type: 0, name: "学习资料", url: null }),
  post("updateOne", { bookmarkId: node.bookmarkId, type: 0, name: null, url: "https://new.invalid" }),
  move(node.bookmarkId, left, right, -1),
]);
const last = await snapshot();
assert.equal(last.version, 12 + count + 4);
assert.equal(last.treeData[right][0].searchKey, "学习资料||xuexiziliao||xxzl||https://new.invalid");
console.log("Concurrent append, edit, move and snapshot checks passed");
