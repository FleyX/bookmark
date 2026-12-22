// Executed inside the isolated Firefox profile in verify-bookmark-browser.mjs.
export async function roundtrip(java) {
  const { pinia, loginInit, replaceSession, waitForNoLogin } = await import("/src/store/index.js");
  const { useTreeDataStore } = await import("/src/store/treeData.js");
  const { createBookmarkSearchCache } = await import("/src/util/BookmarkSearchUtil.js");
  const { default: http } = await import("/src/util/HttpUtil.js");
  const { exportBookmarkHtml } = await import("/src/views/manage/bookmarkTree/helper.js");
  await waitForNoLogin();
  const username = "R" + crypto.randomUUID().slice(0, 8);
  await replaceSession(
    await http.put("/user", null, { username, email: username + "@test.invalid", password: "Sample_123" }),
  );
  await loginInit();
  const store = useTreeDataStore(pinia);
  const upload = async (html) => {
    const body = new FormData();
    body.set("file", new File([html], "导出书签.html", { type: "text/html" }));
    body.set("path", "");
    await http.post("/bookmark/uploadBookmarkFile", null, body, true);
    await store.treeDataCheck(true);
  };
  const shape = (path = "") =>
    (store.totalTreeData[path] || []).map((n) => [
      n.type,
      n.name,
      n.url,
      n.icon,
      n.type ? shape(path + "." + n.bookmarkId) : [],
    ]);
  const icon = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=";
  await upload(`<DL><p>
    <DT><H3>课程 &amp; 工具</H3><DD>Firefox
    <DL><p><DT><H3>资料</H3><DL>
    <DT><A HREF="https://example.invalid/?a=1&amp;b=2" ICON="${icon}">学习资料</A>
    <DT><A HREF="https://example.invalid/other">  🐋 &quot; &lt; &#10; </A></DL>
    <DT><H3>空目录</H3><DL></DL></DL></DL>`);
  const initial = JSON.stringify(shape());
  const html = exportBookmarkHtml(store.totalTreeData);
  const embedded = html.includes('ICON="data:image/png;base64,');
  const placeholder = html.includes('ICON="/static/img/default-website-icon.svg"');
  if (embedded === java || placeholder === java) throw Error("Unexpected ICON handling");
  const root = store.totalTreeData[""][0];
  await http.post("/bookmark/batchDelete", null, { bookmarkIdList: [], pathList: ["." + root.bookmarkId] });
  await store.treeDataCheck(true);
  if (shape().length) throw Error("Tree not cleared");
  await upload(html);
  if (JSON.stringify(shape()) !== initial || store.version !== 3) throw Error("Round trip failed");
  const cache = createBookmarkSearchCache();
  for (const query of ["课程 资料 xxzl", "xuexiziliao", "a=1&b=2"]) {
    const hits = cache.search(store.totalTreeData, store.localChangeSequence, query);
    if (hits.length !== 1 || hits[0].name !== "学习资料") throw Error("Search failed " + query);
  }
  return "Firefox export, reimport and search passed";
}
