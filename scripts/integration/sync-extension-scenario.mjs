// Executed in the extension options page by both isolated Chrome drivers.
export async function scenario(origin) {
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
    for (let i = 0; busy && i < 500; i++) await new Promise(resolve => setTimeout(resolve, 20));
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
    // Chrome has the same siblings in reverse order. The plugin has to
    // run /apply immediately after merge to align them.
    const appFolder = mode === "MERGE" ? await add(path, "共享") : null;
    await add(appFolder ? path + "." + appFolder.bookmarkId : path, "云端", "https://app.invalid/");
    const local = await chrome.bookmarks.create({ parentId, title: mode });
    const link = await chrome.bookmarks.create({ parentId: local.id, title: "本地", url: "https://local.invalid/" });
    const shared = appFolder && await chrome.bookmarks.create({ parentId: local.id, title: "共享" });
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
    async function reconnect() {
      token = await api("POST", "user/login", { str: username, password });
      await chrome.storage.local.set({ token });
      await settle();
      check(currentPairs[0]?.pairId === pairId, "relogin");
      const result = await sendToBackground("syncNow", { pairId });
      check(result.ok && result.pair.syncStatus === "ready", result.message || "syncNow");
    }
    await chrome.storage.local.remove("token");
    if (shared) {
      const edit = (bookmarkId, name, url) => api("POST", "bookmark/updateOne", { bookmarkId, type: 0, name, url });
      const cloudLink = async () => (await api("GET", "bookmark/currentUser"))[path][1];
      const id = (await cloudLink()).bookmarkId;
      await chrome.bookmarks.update(link.id, { title: "离线标题" });
      await edit(id, null, "https://changed.invalid/");
      await reconnect();
      const merged = await cloudLink();
      const [projected] = await chrome.bookmarks.get(link.id);
      check(merged.bookmarkId === id && merged.name === "离线标题" && merged.url === "https://changed.invalid/"
        && projected.title === merged.name && projected.url === merged.url, "different fields");
      await chrome.storage.local.remove("token");
      await chrome.bookmarks.update(link.id, { title: "最后提交" });
      await edit(id, "网页先提交", null);
      await reconnect();
      check((await cloudLink()).name === "最后提交", "same field");
      await chrome.storage.local.remove("token");
      await chrome.bookmarks.move(link.id, { parentId: shared.id });
      await api("POST", "bookmark/batchDelete", { pathList: [], bookmarkIdList: [id] });
      const nestedPath = path + "." + appFolder.bookmarkId;
      const nested = (await api("GET", "bookmark/currentUser"))[nestedPath][0];
      await edit(nested.bookmarkId, "并发编辑", null);
      await chrome.bookmarks.remove((await chrome.bookmarks.getChildren(shared.id)).find(n => n.id !== link.id).id);
      await reconnect();
      check((await chrome.bookmarks.getChildren(shared.id)).length === 0 && await browser() === "共享"
        && await cloud() === "共享" && !(await api("GET", "bookmark/currentUser"))[nestedPath]?.length, "delete wins");
      await fetch(origin + "/drop-next-apply");
      await chrome.bookmarks.create({ parentId: local.id, title: "丢包", url: "https://lost.invalid/" });
      const failed = await sendToBackground("syncNow", { pairId });
      check(!failed.ok && failed.pair?.syncStatus === "retryable" && await cloud() === "共享,丢包", "lost response");
      const created = await cloudLink();
      await edit(created.bookmarkId, "丢包后网页编辑", null);
      await fetch(origin + "/reconnect");
      await chrome.storage.local.remove("token");
    }
    await reconnect();
    check((await sendToBackground("unpairSyncPair", { pairId })).removed, "unpair");
    const remaining = shared ? "共享,丢包后网页编辑" : expected;
    check(await cloud() === remaining && await browser() === remaining, "unpair contents");
    check((await chrome.bookmarks.get(outside.id))[0].title === "范围外", "scope");
  }
}
