// Run against disposable 1.6.0 and Go sites with the same HTTP assertions.
import { readFile, writeFile } from "node:fs/promises";
import { request as httpRequest } from "node:http";
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";

const origin = process.argv[2];
if (!/^http:\/\/127\.0\.0\.1:\d+$/.test(origin)) throw Error("expected isolated loopback site");

async function request(method, path, body, token = "", message = null, code = 0) {
  const response = await fetch(origin + "/bookmark/api" + path, {
    method,
    headers: { "jwt-token": token, "Content-Type": "application/json" },
    body: JSON.stringify(body),
    redirect: "error",
    signal: AbortSignal.timeout(15000),
  });
  assert.equal(response.status, 200);
  const result = await response.json();
  assert.deepEqual(result, { code: message ? (token ? code : -1) : 1, data: message ? null : result.data, message }, path);
  return result.data;
}
async function verifyReplay({ username, body, replay, version, state }, continueFile) {
  const token = await request("POST", "/user/login", { str: username, password: "Sample_123" });
  const { operationId, pairId, profileUuid } = body;
  const current = () => request("GET", "/bookmark/sync/state?" + new URLSearchParams({ operationId, pairId, profileUuid }), undefined, token);
  const snapshot = () => request("GET", "/bookmark/currentUser/snapshot", undefined, token);
  // Compare full web snapshots on the same site only. Icons and pinyin
  // can differ across migration, while revisions and receipts must match.
  const before = await snapshot();
  assert.equal(before.version, version);
  assert.deepEqual(await current(), state);
  assert.deepEqual(await request("POST", "/bookmark/sync/apply", body, token), replay);
  assert.deepEqual(await current(), state);
  assert.deepEqual(await snapshot(), before);
  if (!continueFile) return;

  // After replaying the Java receipt, write through the same migrated pair.
  const next = { pairId, profileUuid, operationId: randomUUID(), revision: state.revision,
    tree: [...state.tree, { title: "迁移后新增", chromeId: "after-transfer", url: "https://after.invalid/" }] };
  const applied = await request("POST", "/bookmark/sync/apply", next, token);
  assert.equal(applied.replayed, false);
  assert.equal(applied.operationId, next.operationId);
  assert.notEqual(applied.revision, state.revision);
  assert.deepEqual(applied.tree.slice(0, -1), state.tree);
  assert.deepEqual(applied.tree.at(-1), { ...next.tree.at(-1), appId: applied.tree.at(-1).appId, children: null });
  assert.ok(applied.tree.at(-1).appId > 0);
  const after = await request("GET", "/bookmark/sync/state?" +
    new URLSearchParams({ pairId, profileUuid, operationId: next.operationId }), undefined, token);
  assert.deepEqual(after.tree, applied.tree);
  assert.equal(after.acceptedOperation.operationId, next.operationId);
  assert.equal((await snapshot()).version, version + 1);
  await writeFile(continueFile, JSON.stringify({ username, body: next, replay: { ...applied, replayed: true },
    version: version + 1, state: after }));
}

if (process.argv[3] === "--restart") {
  await verifyReplay(JSON.parse(await readFile(process.argv[4], "utf8")), process.argv[5]);
  console.log("Restart, relogin and durable replay passed");
  process.exit(0);
}
const username = "T" + randomUUID().slice(0, 8);
const register = (username) => request("PUT", "/user", { username, email: username + "@test.invalid", password: "Sample_123" });
let token = await register(username);
const other = await register("O" + randomUUID().slice(0, 8));
const post = (path, body, message, key = token, code) => request("POST", "/bookmark/sync/" + path, body, key, message, code);
const add = (path, name, url = "") => request("PUT", "/bookmark", { path, name, type: url ? 0 : 1, url }, token);
const pin = (bookmarkId) => request("PUT", "/home/pin", { bookmarkId }, token);
const pins = async () => (await request("GET", "/home/pin", undefined, token)).filter(n => n.id !== null);
const snapshot = () => request("GET", "/bookmark/currentUser/snapshot", undefined, token);
const state = ({ pairId, profileUuid }, message, key = token) =>
  request("GET", "/bookmark/sync/state?" + new URLSearchParams({ pairId, profileUuid }), undefined, key, message);
const remove = (pair, message) => request("DELETE", "/bookmark/sync/unpair", pair, token, message);
const preview = (body, message) => post("overwrite/preview", body, message);
const confirm = (body, message) => post("overwrite/confirm", body, message);
const finalize = (body, message) => post("overwrite/finalize", body, message);
const merge = (body, message, key) => post("merge", body, message, key);
const pair = (root) => ({ pairId: randomUUID(), profileUuid: randomUUID(), chromeRootId: "1", appRootBookmarkId: root.bookmarkId, chromeTree: [] });
const link = (id, title = "重复", url = "https://example.invalid/") => ({ id, title, url });
const root = await add("", "部分同步");
const path = "." + root.bookmarkId;
const outside = await add("", "外部");
const folder = await add(path, "目录");
const first = await add(path, "重复", link().url);
const second = await add(path, "重复", link().url);
const a = pair(root);
a.chromeTree = [{ id: "2", title: "目录", children: [link("3", "子节点")] }, link("4"), link("5"), link("6", "新增")];
await merge(a, "您尚未登录", "");
await merge(a, "应用同步目录不存在或无权访问", other);
await post("merge", { ...a, chromeTree: null }, "Chrome 子树不能为空", token, -2);
await merge({ ...a, chromeTree: [link("4"), link("4")] }, "Chrome 子树存在重复节点 id：4");
await merge({ ...a, copyAssociations: [{ appBookmarkId: outside.bookmarkId, chromeId: "5", chromeParentId: "1" }] }, "复制条目不在当前应用同步目录内");
await state(a, "同步目录对不存在");
const before = await snapshot();
const merged = await merge(a);
assert.deepEqual(merged.tree.map(n => n.chromeId), ["2", "4", "5", "6"]);
assert.deepEqual(merged.tree.slice(1, 3).map(n => n.appId), [first.bookmarkId, second.bookmarkId]);
assert.deepEqual(merged.tree[0], { appId: folder.bookmarkId, chromeId: "2", title: "目录", url: null,
  children: [{ appId: merged.tree[0].children[0].appId, chromeId: "3", title: "子节点", url: link().url, children: null }] });
assert.deepEqual(await merge(a), merged);
assert.equal((await snapshot()).version, before.version + 1);
const initial = await state(a);
assert.deepEqual(initial, { ...merged, revision: initial.revision, appRevision: initial.appRevision, acceptedOperation: null });
assert.match(initial.revision, /^[0-9a-f]{64}$/);
await merge({ ...a, pairId: randomUUID() }, "该 Chrome 目录已建立同步配对");
await merge({ ...a, pairId: randomUUID(), chromeRootId: "7", appRootBookmarkId: folder.bookmarkId }, "同步目录范围重叠，请先移开重叠目录");
await merge({ ...a, appRootBookmarkId: outside.bookmarkId }, "配对标识已绑定到其他目录或账号");
await state(a, "同步目录对与当前账号或 Chrome 配置文件不匹配", other);
await remove({ ...a, profileUuid: randomUUID() }, "配对标识已绑定到其他目录或账号");
token = await request("POST", "/user/login", { str: username, password: "Sample_123" });
assert.deepEqual(await state(a), initial);

const nestedId = merged.tree[0].children[0].appId;
const retained = await pin(first.bookmarkId);
const discarded = await pin(nestedId);
const pinnedIds = async () => (await pins()).map(n => [n.id, n.bookmarkId]);
assert.deepEqual(await pinnedIds(), [[retained.id, first.bookmarkId], [discarded.id, nestedId]]);
if (process.argv[3] !== "--java") {
  const nested = (await snapshot()).treeData[path + "." + folder.bookmarkId][0];
  assert.equal(nested.bookmarkId, nestedId);
  assert.equal(nested.icon, "/static/img/default-website-icon.svg");
  assert.equal((await pins())[1].icon, nested.icon);
}

const b = { ...pair(root), chromeRootTitle: "收藏", chromeRootParentId: "0", direction: "KEEP_BROWSER",
  chromeTree: [link("4", "重复", "https://EXAMPLE.invalid"), link("5"), link("6", "新内容")] };
const unchanged = await snapshot();
const planned = await preview(b);
assert.equal(planned.deletedCount, 3);
assert.deepEqual(planned.affectedProfiles, [{ pairId: a.pairId, profileUuid: a.profileUuid, appRootBookmarkId: root.bookmarkId }]);
assert.deepEqual(planned.tree.map(n => n.appId), [first.bookmarkId, second.bookmarkId, null]);
assert.equal(planned.appRevision, initial.appRevision);
assert.deepEqual(await snapshot(), unchanged);
await state(b, "同步目录对不存在");
const submit = { ...b, operationId: randomUUID(), fingerprint: planned.fingerprint };
const stale = { stale: true, replayed: false, preview: null, pairId: null, operationId: null, revision: null, tree: null };
assert.deepEqual(await confirm({ ...submit, receiptOnly: true }), stale);
const drift = await confirm({ ...submit, chromeTree: [] });
assert.deepEqual(drift, { ...stale, preview: await preview({ ...b, chromeTree: [] }) });
assert.deepEqual(await snapshot(), unchanged);
await add(path, "预览后新增");
const fresh = await preview(b);
assert.deepEqual(await confirm(submit), { ...stale, preview: fresh });
assert.equal(fresh.deletedCount, 4);
assert.deepEqual(await pinnedIds(), [[retained.id, first.bookmarkId], [discarded.id, nestedId]]);
submit.fingerprint = fresh.fingerprint;
const applied = await confirm(submit);
assert.deepEqual(applied, { stale: false, replayed: false, preview: null, pairId: b.pairId, operationId: submit.operationId, revision: applied.revision, tree: applied.tree });
assert.deepEqual(await confirm(submit), { ...applied, replayed: true });
assert.equal((await state(b)).revision, applied.revision);
assert.equal((await snapshot()).version, unchanged.version + 2);
assert.deepEqual((await snapshot()).treeData[path].map(n => n.name), ["重复", "重复", "新内容"]);
const replacementId = applied.tree[2].appId;
assert.ok(replacementId && ![nestedId, merged.tree[3].appId].includes(replacementId));
const mappings = async pair => (await state(pair)).tree.map(n => [n.appId, n.chromeId]);
assert.deepEqual(await mappings(a), [[first.bookmarkId, "4"], [second.bookmarkId, "5"], [replacementId, null]]);
assert.deepEqual(await mappings(b), [[first.bookmarkId, "4"], [second.bookmarkId, "5"], [replacementId, "6"]]);
assert.deepEqual(await pinnedIds(), [[retained.id, first.bookmarkId]]);
assert.equal((await pins())[0].url, b.chromeTree[0].url);
if (process.argv[3] !== "--java") {
  assert.equal((await snapshot()).treeData[path][2].icon, "/static/img/default-website-icon.svg");
}
console.log("Pin and mapping retention, deletion and replacement passed", process.argv[3]);
assert.deepEqual((await snapshot()).treeData[""], unchanged.treeData[""]);

const c = { ...b, ...pair(root), direction: "KEEP_APP", chromeTree: [link("20"), { id: "21", title: "删除", children: [link("22")] }] };
const keep = await preview(c);
assert.equal(keep.deletedCount, 2);
const app = { ...c, fingerprint: keep.fingerprint, operationId: randomUUID() };
const pending = await confirm(app);
assert.equal(pending.revision, keep.appRevision);
assert.deepEqual(pending.tree.map(n => n.chromeId), ["20", null, null]);
const finish = { pairId: c.pairId, profileUuid: c.profileUuid, confirmationId: app.operationId, finalizeOperationId: randomUUID(),
  tree: pending.tree.map((n, i) => ({ ...n, chromeId: String(i + 20) })) };
await finalize({ ...finish, tree: [] }, "首次同步完成结果与确认预览不一致");
assert.deepEqual((await state(c)).tree, pending.tree);
await add(path, "确认后新增");
await finalize(finish, "应用书签在首次同步确认后发生变化，请重新预览并确认");
assert.equal((await confirm({ ...app, chromeTree: [] })).stale, true);
const refreshed = await preview(c);
app.operationId = randomUUID();
app.fingerprint = refreshed.fingerprint;
const retry = await confirm(app);
finish.confirmationId = app.operationId;
finish.tree = retry.tree.map((n, i) => ({ ...n, chromeId: String(i + 20) }));
const finalBefore = await snapshot();
const completed = await finalize(finish);
assert.deepEqual(completed, { operationId: finish.finalizeOperationId, revision: refreshed.appRevision, tree: finish.tree, replayed: false });
assert.deepEqual(await finalize(finish), { ...completed, replayed: true });
assert.deepEqual((await state(c)).tree, finish.tree);
assert.deepEqual(await snapshot(), finalBefore);
await remove(c);
await remove(c);
await state(c, "同步目录对不存在");
assert.deepEqual(await snapshot(), finalBefore);
console.log("Pairing, overwrite, replay, stale confirmation and explicit null contracts passed", process.argv[3]);

// Replacing a binding must leave the old pair intact until confirmation.
const replace = { ...b, pairId: randomUUID(), replacementPairId: b.pairId };
const replacement = await preview(replace);
const replacementBody = { ...replace, operationId: randomUUID(), fingerprint: replacement.fingerprint };
const old = await state(b);
const witness = pair(root);
await merge(witness);
assert.equal((await confirm(replacementBody)).stale, true);
assert.deepEqual(await state(b), old);
await state(replace, "同步目录对不存在");
replacementBody.fingerprint = (await preview(replace)).fingerprint;
assert.equal((await confirm(replacementBody)).stale, false);
await state(b, "同步目录对不存在");
assert.deepEqual((await state(replace)).tree.map(n => n.chromeId), ["4", "5", "6"]);

const copyRoot = await add("", "复制");
const copyPath = "." + copyRoot.bookmarkId;
const source = await add(copyPath, "原始标题", link().url);
const copies = { ...pair(copyRoot), chromeTree: [link("99", "浏览器已编辑")],
  copyAssociations: [{ appBookmarkId: source.bookmarkId, chromeId: "99", chromeParentId: "1" }] };
const copied = await merge(copies);
assert.deepEqual(copied.tree.map(n => [n.appId, n.chromeId, n.title]), [[source.bookmarkId, "99", "原始标题"]]);
assert.deepEqual(await merge({ ...copies, copyAssociations: [] }), copied);

const move = (bookmarkId, sourcePath, targetPath) => request("POST", "/bookmark/moveNode", { bookmarkId, sourcePath, targetPath, sort: -1 }, token);
const dest = "." + outside.bookmarkId;
await move(copyRoot.bookmarkId, "", dest);
assert.deepEqual((await state(copies)).tree, copied.tree);
await move(source.bookmarkId, dest + copyPath, dest);
assert.deepEqual((await state(copies)).tree, []);
if (process.argv[3] !== "--java") {
  // V32 did not cascade a root deletion or immediately drop moved-out mappings.
  await move(source.bookmarkId, dest, dest + copyPath);
  assert.equal((await state(copies)).tree[0].chromeId, null);
  await request("POST", "/bookmark/batchDelete", { pathList: [dest], bookmarkIdList: [] }, token);
  await state(copies, "同步目录对不存在");
  const parallel = pair(await add("", "并发"));
  const concurrent = await Promise.all([parallel, { ...parallel, pairId: randomUUID() }].map(async body => {
    const response = await fetch(origin + "/bookmark/api/bookmark/sync/merge", {
      method: "POST", body: JSON.stringify(body), headers: { "Content-Type": "application/json", "jwt-token": token },
    });
    return (await response.json()).code;
  }));
  assert.deepEqual(concurrent.sort(), [0, 1]);
}
console.log("Replacement, copy associations, moving and scope checks passed", process.argv[3]);

if (process.argv[3] !== "--java") {
  const guarded = { ...b, ...pair(await add("", "新的同步目录")), profileUuid: replace.profileUuid, chromeRootId: "linked" };
  await merge({ ...guarded, chromeRootId: "4" }, "同步目录范围重叠，请先移开重叠目录");
  await merge({ ...guarded, chromeTree: [{ id: replace.chromeRootId, title: "另一范围" }] }, "同步目录范围重叠，请先移开重叠目录");
  const keepApp = { ...guarded, direction: "KEEP_APP" };
  await add("." + guarded.appRootBookmarkId, "新目录");
  const operationId = randomUUID();
  const accepted = await confirm({ ...keepApp, operationId, fingerprint: (await preview(keepApp)).fingerprint });
  await finalize({
    pairId: guarded.pairId, profileUuid: guarded.profileUuid, confirmationId: operationId,
    finalizeOperationId: randomUUID(), tree: [{ ...accepted.tree[0], chromeId: "4" }],
  }, "同步目录范围重叠，请先移开重叠目录");
  assert.deepEqual((await state(guarded)).tree, accepted.tree);
}

const incremental = pair(await add("", "增量"));
const basePath = "." + incremental.appRootBookmarkId;
const original = await add(basePath, "云端副本", link().url);
incremental.chromeTree = [{ id: "A", title: "父目录", children: [link("B"), link("C")] }];
await merge(incremental);
const { profileUuid, pairId } = incremental;
const apply = (body, message, key, code) => post("apply", body, message, key, code);
const read = (operationId) => request("GET", "/bookmark/sync/state?" +
  new URLSearchParams({ pairId, profileUuid, operationId }), undefined, token);
const plan = ({ revision, tree }) => ({ pairId, profileUuid, operationId: randomUUID(), revision, tree });
const start = await state(incremental);
const bind = { ...plan(start), copyAssociations: [{ appBookmarkId: original.bookmarkId, chromeId: "D", chromeParentId: "1" }] };
const version = (await snapshot()).version;
await apply(bind, "您尚未登录", "");
await apply(bind, "同步目录对与当前账号或 Chrome 配置文件不匹配", other);
await apply({ ...bind, profileUuid: randomUUID() }, "同步目录对与当前账号或 Chrome 配置文件不匹配");
await apply({ ...bind, revision: "" }, "应用侧修订号不能为空", token, -2);
await apply({ ...bind, tree: null }, "同步子树不能为空", token, -2);
await apply({ ...bind, tree: [null] }, "同步书签节点不能为空");
await apply({ ...bind, tree: [{ title: "越界", appId: root.bookmarkId }] }, "应用书签不在当前同步目录内：" + root.bookmarkId);
await apply({ ...bind, copyAssociations: [{ ...bind.copyAssociations[0], chromeParentId: "A" }] }, "复制条目不在当前 Chrome 同步目录位置");
assert.deepEqual(await read(bind.operationId), start);
const bound = await apply(bind);
assert.equal(bound.tree[0].chromeId, "D");
assert.notEqual(bound.revision, start.revision);
assert.equal((await state(incremental)).appRevision, start.appRevision);
const rediscover = plan(bound);
rediscover.tree = bound.tree.map(n => ({ ...n, appId: null }));
const same = await apply(rediscover);
assert.deepEqual(same, { ...bound, operationId: rediscover.operationId });
assert.equal((await read(bind.operationId)).acceptedOperation, null);
assert.equal((await snapshot()).version, version);
const staleMessage = "应用书签已在其他位置更新，请重新同步";
await apply({ ...bind, operationId: randomUUID() }, staleMessage);
const nestedPair = { ...pair({ bookmarkId: bound.tree[1].appId }), chromeTree: [link("x"), link("y")] };
await merge(nestedPair);
const inner = (await state(nestedPair)).tree;
const moveOut = plan(same);
moveOut.tree = [same.tree[0], { ...same.tree[1], children: [same.tree[1].children[1]] }, same.tree[1].children[0]];
const moved = await apply(moveOut);
assert.deepEqual((await state(nestedPair)).tree, [inner[1]]);
assert.equal((await snapshot()).version, version + 1);
if (process.argv[3] !== "--java") {
  const back = await apply({ ...plan(moved), tree: same.tree });
  assert.deepEqual((await state(nestedPair)).tree, [{ ...inner[0], chromeId: null }, inner[1]]);
  assert.deepEqual(back.tree, same.tree);
  const peer = { ...pair(await add("", "同一配置文件")), profileUuid, chromeRootId: "peer", chromeTree: [link("peer-link")] };
  await merge(peer);
  const unchanged = await snapshot();
  for (const chromeId of ["peer", "peer-link"]) {
    const foreign = { ...plan(back), replacementPairId: peer.pairId, tree: [{ title: "跨配对", chromeId }] };
    await apply(foreign, "同步目录范围重叠，请先移开重叠目录");
    assert.equal((await read(foreign.operationId)).acceptedOperation, null);
  }
  assert.deepEqual(await snapshot(), unchanged);
  await move(peer.appRootBookmarkId, "", basePath);
  const overlap = plan(await state(incremental));
  await apply({ ...overlap, tree: [] }, "同步目录范围重叠，请先移开重叠目录");
  assert.deepEqual((await state(incremental)).tree, overlap.tree);
  await move(peer.appRootBookmarkId, basePath, "");
  const beforeRace = (await snapshot()).version;
  const requests = ["one", "two"].map(title => ({ ...plan(back), tree: [...back.tree, { title }] }));
  const codes = await Promise.all(requests.map(async body => (await (await fetch(origin + "/bookmark/api/bookmark/sync/apply", {
    method: "POST", body: JSON.stringify(body), headers: { "Content-Type": "application/json", "jwt-token": token },
  })).json()).code));
  assert.deepEqual(codes.slice().sort(), [0, 1]);
  assert.equal((await snapshot()).version, beforeRace + 1);
  assert.equal((await read(requests[codes.indexOf(0)].operationId)).acceptedOperation, null);
}
const beforeLoss = (await snapshot()).version;
const lost = plan(await state(incremental));
lost.tree = [{ title: "新目录", chromeId: "E", children: [{ ...same.tree[1].children[0], title: "移动后保留" },
  { title: "新增链接", chromeId: "F", url: "https://new.invalid/" }] }];
// Discard the response at the HTTP header boundary, before decoding any body.
await new Promise((resolve, reject) => {
  const req = httpRequest(origin + "/bookmark/api/bookmark/sync/apply", {
    method: "POST", headers: { "Content-Type": "application/json", "jwt-token": token },
  }, response => {
    response.destroy();
    resolve();
  });
  req.on("error", reject);
  req.end(JSON.stringify(lost));
});
const committed = await read(lost.operationId);
const { acceptedAt, ...accepted } = committed.acceptedOperation;
assert.match(acceptedAt, /^\d{13}$/);
assert.deepEqual(accepted, { operationId: lost.operationId, tree: committed.tree, revision: committed.revision });
assert.deepEqual(committed.tree, [{ ...lost.tree[0], url: null, appId: committed.tree[0].appId,
  children: [lost.tree[0].children[0], { ...lost.tree[0].children[1], children: null, appId: committed.tree[0].children[1].appId }] }]);
assert.equal((await snapshot()).version, beforeLoss + 1);
const replay = { ...accepted, replayed: true };
assert.deepEqual(await apply(lost), replay);
await add(basePath, "后续网页更改");
const later = await read(lost.operationId);
assert.notEqual(later.revision, accepted.revision);
assert.deepEqual(later.acceptedOperation, committed.acceptedOperation);
const fixture = { username, body: lost, replay, state: later, version: (await snapshot()).version };
assert.equal(fixture.version, beforeLoss + 2);
await verifyReplay(fixture);
if (process.argv[4]) await writeFile(process.argv[4], JSON.stringify(fixture));
console.log("Incremental apply, mapping recovery, moves, versions, response loss and replay passed", process.argv[3]);
