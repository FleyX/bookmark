importScripts("static/js/config.js");

var ADD_BOOKMARK_MENU_ID = "addBookmark";
var BOOKMARK_DRAFT_PREFIX = "bookmarkDraft:";
var SYNC_PROFILE_KEY = "syncProfileUuid";
var SYNC_PAIR_PREFIX = "syncPair:";
var SYNC_PENDING_PREFIX = "syncPending:";
var UUID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;
var syncTaskTail = Promise.resolve();

chrome.runtime.onInstalled.addListener(() => {
  chrome.contextMenus.removeAll(function () {
    void chrome.runtime.lastError;
    chrome.contextMenus.create(
      {
        title: '添加到书签',
        id: ADD_BOOKMARK_MENU_ID,
      },
      function () {
        void chrome.runtime.lastError;
      }
    );
  });
});

chrome.contextMenus.onClicked.addListener(async function (info, tab) {
  if (info.menuItemId !== ADD_BOOKMARK_MENU_ID) {
    return;
  }
  if (!tab || !isHttpPage(tab.url)) {
    await openBookmarkErrorWindow("unsupported");
    return;
  }
  await openBookmarkForTab(tab);
});

async function openBookmarkForTab (tab) {
  let draftId = crypto.randomUUID();
  let draftKey = BOOKMARK_DRAFT_PREFIX + draftId;
  try {
    await setSessionVal(draftKey, {
      name: typeof tab.title === "string" && tab.title.trim() ? tab.title : tab.url,
      url: tab.url
    });
    await openBookmarkWindow("#draft=" + draftId);
  } catch (err) {
    await removeSessionVal(draftKey);
    await openBookmarkErrorWindow("open-failed");
  }
}

function openBookmarkWindow (hash) {
  return new Promise((resolve, reject) => {
    chrome.windows.create({
      type: "popup",
      url: chrome.runtime.getURL("bookmark/index.html") + hash,
      width: 560,
      height: 720
    }, function (window) {
      if (chrome.runtime.lastError || !window) {
        reject(new Error("收藏窗口打开失败"));
        return;
      }
      resolve(window);
    });
  });
}

async function openBookmarkErrorWindow (marker) {
  try {
    await openBookmarkWindow("#" + marker);
  } catch (err) {
    // 窗口创建失败时没有可用的扩展界面可展示错误。
  }
}

function isHttpPage (url) {
  try {
    let protocol = new URL(url).protocol;
    return protocol === "http:" || protocol === "https:";
  } catch (err) {
    return false;
  }
}


// 接收content/popup/options发送的消息
chrome.runtime.onMessage.addListener(function (data, sender, sendResponse) {
  if (!data || data.receiver !== "background") {
    return;
  }

  let trusted = false;
  let syncMessage = data.code === "getSyncState" || data.code === "startSyncPair" || data.code === "retrySyncPair";
  if (data.code == 'setToken') {
    trusted = isTrustedLoginContentSender(sender);
  } else if (data.code == 'getToken' || data.code == "clearToken") {
    trusted = isTrustedPopupSender(sender);
  } else if (syncMessage) {
    trusted = isTrustedOptionsSender(sender);
  }
  if (!trusted) {
    return;
  }

  let handler = syncMessage
    ? handleSyncMessage(data.code, data.data)
    : handleSessionMessage(data.code, data.data, sender);
  handler.then(sendResponse, function (err) {
    sendResponse({ ok: false, message: err && err.message ? err.message : "操作失败，请重试" });
  });
  return true;
})

async function handleSessionMessage (code, data, sender) {
  if (code == 'setToken') {
    if (!checkTokenValid(data)) {
      return { ok: false };
    }
    await setVal("token", data);
    notifyBookmarkLoginCompleted(sender);
    return { ok: true, authenticated: true };
  } else if (code == 'getToken') {
    let token = await getVal("token");
    return { ok: true, authenticated: Boolean(token) };
  } else if (code == "clearToken") {
    await clearVal("token");
    return { ok: true, authenticated: false };
  }
  return { ok: false };
}

function handleSyncMessage (code, data) {
  return runSerializedSyncTask(async function () {
    if (code === "getSyncState") {
      return getSyncState();
    }
    if (code === "startSyncPair") {
      return startSyncPair(data);
    }
    if (code === "retrySyncPair") {
      return retrySyncPair();
    }
    throw new Error("不支持的同步操作");
  });
}

function runSerializedSyncTask (task) {
  let result = syncTaskTail.then(task, task);
  syncTaskTail = result.catch(function () {
    // 串行队列吞掉单个任务失败，下一次尝试仍可继续。
  });
  return result;
}

async function getSyncState () {
  let session = await getSessionAccount();
  if (!session) {
    return {
      ok: true,
      authenticated: false,
      bookmarksPermission: false,
      appDirectories: [],
      pair: null,
      pending: null
    };
  }

  let bookmarksPermission = await hasBookmarksPermission();
  let snapshot = await getCurrentSnapshot(session.token);
  if (!snapshot) {
    await clearTokenIfCurrent(session.token);
    return {
      ok: true,
      authenticated: false,
      bookmarksPermission: false,
      appDirectories: [],
      pair: null,
      pending: null
    };
  }

  let pair = await getLatestSyncPair(session.userId);
  let pending = await getLatestPending(session.userId);
  return {
    ok: true,
    authenticated: true,
    bookmarksPermission,
    appDirectories: buildAppDirectories(snapshot.treeData),
    pair: pair ? sanitizePair(pair) : null,
    pending: pending ? sanitizePending(pending) : null
  };
}

async function startSyncPair (data) {
  let session = await getSessionAccount();
  if (!session) {
    throw new Error("请先登录签签世界");
  }
  if (!await hasBookmarksPermission()) {
    throw new Error("请先授权访问 Chrome 书签");
  }
  if (!data || !Number.isInteger(data.appRootBookmarkId) || typeof data.chromeRootId !== "string"
      || data.chromeRootId.trim() === "") {
    throw new Error("请选择完整的同步目录");
  }

  let snapshot = await getCurrentSnapshot(session.token);
  if (!snapshot) {
    await clearTokenIfCurrent(session.token);
    throw new Error("登录已失效，请重新登录");
  }
  let appDirectory = findAppDirectory(snapshot.treeData, data.appRootBookmarkId);
  if (!appDirectory) {
    throw new Error("所选应用目录不存在或不是目录");
  }
  let chromeDirectory = await getChromeDirectory(data.chromeRootId);
  if (!chromeDirectory) {
    throw new Error("所选 Chrome 目录不存在或不是目录");
  }

  let profileUuid = await getOrCreateProfileUuid();
  let pairId = typeof data.pairId === "string" && UUID_PATTERN.test(data.pairId) ? data.pairId : crypto.randomUUID();
  let pending = {
    pairId,
    profileUuid,
    chromeRootId: chromeDirectory.id,
    chromeRootTitle: chromeDirectory.title || "未命名目录",
    appRootBookmarkId: appDirectory.id,
    appRootTitle: appDirectory.name || "未命名目录",
    createdAt: Date.now(),
    updatedAt: Date.now(),
    lastError: null,
    copyAssociations: {},
    inFlight: null
  };
  await setVal(pendingKey(session.userId, pairId), pending);
  return mergePair(session, pending);
}

async function retrySyncPair () {
  let session = await getSessionAccount();
  if (!session) {
    throw new Error("请先登录签签世界");
  }
  if (!await hasBookmarksPermission()) {
    throw new Error("请先授权访问 Chrome 书签");
  }
  let pending = await getLatestPending(session.userId);
  if (!pending) {
    throw new Error("没有可重试的同步请求");
  }
  pending.lastError = null;
  pending.updatedAt = Date.now();
  await setVal(pendingKey(session.userId, pending.pairId), pending);
  return mergePair(session, pending);
}

async function mergePair (session, pending) {
  try {
    let chromeRoot = await getChromeDirectory(pending.chromeRootId);
    if (!chromeRoot) {
      throw new Error("Chrome 同步目录已不存在");
    }
    pending = normalizePendingSync(pending);
    await reconcilePendingCopies(session, pending, chromeRoot);
    let copyAssociations = buildCopyAssociationBodies(pending, chromeRoot);
    await assertActiveSession(session);
    let response = await requestJson(bookmarkHost + "/bookmark/api/bookmark/sync/merge", {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "jwt-token": session.token
      },
      body: JSON.stringify({
        pairId: pending.pairId,
        profileUuid: pending.profileUuid,
        chromeRootId: pending.chromeRootId,
        appRootBookmarkId: pending.appRootBookmarkId,
        chromeTree: toChromeSyncTree(chromeRoot.children || []),
        copyAssociations
      })
    });
    if (response.code === -1) {
      await clearTokenIfCurrent(session.token);
      throw new Error("登录已失效，请重新登录");
    }
    if (response.code !== 1 || !response.data || !Array.isArray(response.data.tree)) {
      throw new Error(response.message || "同步合并失败，请重试");
    }

    await assertActiveSession(session);
    let items = {};
    await createMissingChromeNodes(session, pending, pending.chromeRootId, response.data.tree, items);
    await assertActiveSession(session);
    let pair = Object.assign({}, pending, {
      items,
      tree: response.data.tree,
      createdAt: pending.createdAt || Date.now(),
      updatedAt: Date.now(),
      lastError: null
    });
    await setVal(pairKey(session.userId, pending.pairId), pair);
    await clearVal(pendingKey(session.userId, pending.pairId));
    return {
      ok: true,
      pair: sanitizePair(pair)
    };
  } catch (err) {
    pending.lastError = err && err.message ? err.message : "同步失败，请重试";
    pending.updatedAt = Date.now();
    await setVal(pendingKey(session.userId, pending.pairId), pending);
    throw err;
  }
}

async function createMissingChromeNodes (session, pending, parentId, nodes, items) {
  for (let node of nodes) {
    await assertActiveSession(session);
    let chromeId = typeof node.chromeId === "string" && node.chromeId ? node.chromeId : null;
    if (chromeId) {
      await assertChromeNodeAtPosition(chromeId, parentId, pending.chromeRootId, node.url == null);
    } else {
      await assertChromeParentChain(parentId, pending.chromeRootId);
      chromeId = await createChromeCopyWithIntent(session, pending, parentId, node);
    }
    items[String(node.appId)] = chromeId;
    if (Array.isArray(node.children) && node.children.length > 0) {
      await assertActiveSession(session);
      await assertChromeNodeAtPosition(chromeId, parentId, pending.chromeRootId, true);
      await createMissingChromeNodes(session, pending, chromeId, node.children, items);
    }
  }
}

async function createChromeCopyWithIntent (session, pending, parentId, node) {
  let parentChildren = await getChromeChildren(parentId);
  pending.inFlight = {
    parentChromeId: parentId,
    appId: node.appId,
    title: typeof node.title === "string" ? node.title : "",
    url: typeof node.url === "string" ? node.url : null,
    siblingIds: parentChildren.map(function (item) {
      return String(item.id);
    }),
    startedAt: Date.now()
  };
  pending.updatedAt = Date.now();
  await setVal(pendingKey(session.userId, pending.pairId), pending);
  await assertChromeParentChain(parentId, pending.chromeRootId);
  await assertActiveSession(session);

  let created = await createChromeBookmark(parentId, node);
  pending.copyAssociations[String(node.appId)] = {
    chromeId: String(created.id),
    chromeParentId: parentId
  };
  pending.inFlight = null;
  pending.updatedAt = Date.now();
  // 即使创建后立即退出或切换账号，也先保存已创建条目的对应关系。
  await setVal(pendingKey(session.userId, pending.pairId), pending);
  await assertChromeNodeAtPosition(String(created.id), parentId, pending.chromeRootId, node.url == null);
  return String(created.id);
}

async function reconcilePendingCopies (session, pending, chromeRoot) {
  let index = indexChromeSubtree(chromeRoot);
  if (pending.inFlight) {
    reconcileInFlightCopy(pending, index);
  }
  pruneCopyAssociations(pending, index);
  pending.updatedAt = Date.now();
  await setVal(pendingKey(session.userId, pending.pairId), pending);
}

function reconcileInFlightCopy (pending, index) {
  let intent = pending.inFlight;
  let parent = index.nodes.get(intent.parentChromeId);
  if (!parent || typeof parent.url === "string") {
    throw new Error("上次复制所在的 Chrome 目录已移动或不存在，请重试");
  }
  let siblingIds = new Set(Array.isArray(intent.siblingIds) ? intent.siblingIds.map(String) : []);
  let candidates = (Array.isArray(parent.children) ? parent.children : []).filter(function (item) {
    if (siblingIds.has(String(item.id)) || item.title !== intent.title) {
      return false;
    }
    if (intent.url == null) {
      return typeof item.url !== "string";
    }
    return typeof item.url === "string" && sameBrowserUrl(item.url, intent.url);
  });
  if (candidates.length > 1) {
    throw new Error("上次复制结果存在多个候选，请整理 Chrome 书签后重试");
  }
  if (candidates.length === 1) {
    pending.copyAssociations[String(intent.appId)] = {
      chromeId: String(candidates[0].id),
      chromeParentId: intent.parentChromeId
    };
  }
  pending.inFlight = null;
}

function sameBrowserUrl (left, right) {
  if (left === right) {
    return true;
  }
  try {
    return new URL(left).href === new URL(right).href;
  } catch (err) {
    return false;
  }
}

function buildCopyAssociationBodies (pending, chromeRoot) {
  let index = indexChromeSubtree(chromeRoot);
  pruneCopyAssociations(pending, index);
  let chromeIds = new Set();
  return Object.keys(pending.copyAssociations).map(function (appId) {
    let association = pending.copyAssociations[appId];
    if (!/^\d+$/.test(appId) || !association || typeof association.chromeId !== "string"
        || typeof association.chromeParentId !== "string") {
      throw new Error("已复制书签对应关系无效，请重试");
    }
    if (chromeIds.has(association.chromeId)) {
      throw new Error("已复制书签对应关系存在冲突，请重试");
    }
    chromeIds.add(association.chromeId);
    return {
      appBookmarkId: Number(appId),
      chromeId: association.chromeId,
      chromeParentId: association.chromeParentId
    };
  });
}

function pruneCopyAssociations (pending, index) {
  Object.keys(pending.copyAssociations).forEach(function (appId) {
    let association = pending.copyAssociations[appId];
    let node = association && index.nodes.get(String(association.chromeId));
    if (!node || index.parents.get(String(association.chromeId)) !== association.chromeParentId) {
      delete pending.copyAssociations[appId];
    }
  });
}

function indexChromeSubtree (root) {
  let nodes = new Map();
  let parents = new Map();
  if (!root || typeof root.id !== "string") {
    return { nodes, parents };
  }
  nodes.set(root.id, root);
  function visit (parent) {
    let children = Array.isArray(parent.children) ? parent.children : [];
    children.forEach(function (child) {
      nodes.set(String(child.id), child);
      parents.set(String(child.id), String(parent.id));
      visit(child);
    });
  }
  visit(root);
  return { nodes, parents };
}

function normalizePendingSync (pending) {
  if (!pending.copyAssociations || typeof pending.copyAssociations !== "object") {
    pending.copyAssociations = {};
  }
  if (!Object.prototype.hasOwnProperty.call(pending, "inFlight")) {
    pending.inFlight = null;
  }
  return pending;
}

function toChromeSyncTree (nodes) {
  return nodes.map(function (node) {
    let result = {
      id: String(node.id),
      title: typeof node.title === "string" ? node.title : ""
    };
    if (typeof node.url === "string") {
      result.url = node.url;
    } else {
      result.children = toChromeSyncTree(Array.isArray(node.children) ? node.children : []);
    }
    return result;
  });
}

function buildAppDirectories (treeData) {
  let directories = [];
  let visited = new Set();

  function visit (parentPath, depth) {
    let children = treeData && Array.isArray(treeData[parentPath]) ? treeData[parentPath] : [];
    children.forEach(function (item) {
      if (!item || item.type !== 1 || !Number.isInteger(item.bookmarkId)) {
        return;
      }
      let path = parentPath + "." + item.bookmarkId;
      if (visited.has(path)) {
        return;
      }
      visited.add(path);
      directories.push({
        id: item.bookmarkId,
        name: typeof item.name === "string" ? item.name : "",
        depth
      });
      visit(path, depth + 1);
    });
  }

  visit("", 0);
  return directories;
}

function findAppDirectory (treeData, bookmarkId) {
  return buildAppDirectories(treeData).find(function (item) {
    return item.id === bookmarkId;
  }) || null;
}

function getCurrentSnapshot (token) {
  return requestJson(bookmarkHost + "/bookmark/api/bookmark/currentUser/snapshot", {
    method: "GET",
    headers: {
      "jwt-token": token
    }
  }).then(function (response) {
    if (response.code === -1) {
      return null;
    }
    if (response.code !== 1 || !response.data || !response.data.treeData) {
      throw new Error(response.message || "读取应用目录失败");
    }
    return response.data;
  });
}

async function requestJson (url, options) {
  let response = await fetch(url, Object.assign({}, options, { redirect: "error" }));
  if (!response.ok) {
    throw new Error("网络请求失败，请稍后重试");
  }
  let result = await response.json();
  if (!result || typeof result.code !== "number") {
    throw new Error("服务端响应格式无效");
  }
  return result;
}

async function getSessionAccount () {
  let token = await getVal("token");
  if (!checkTokenValid(token)) {
    return null;
  }
  let payload = getTokenPayload(token);
  let rawUserId = payload && payload.userId;
  let userId = typeof rawUserId === "string" || Number.isInteger(rawUserId) ? String(rawUserId) : "";
  if (!/^\d+$/.test(userId)) {
    return null;
  }
  return { token, userId };
}

async function getOrCreateProfileUuid () {
  let profileUuid = await getVal(SYNC_PROFILE_KEY);
  if (typeof profileUuid === "string" && UUID_PATTERN.test(profileUuid)) {
    return profileUuid;
  }
  profileUuid = crypto.randomUUID();
  await setVal(SYNC_PROFILE_KEY, profileUuid);
  return profileUuid;
}

function pairKey (userId, pairId) {
  return SYNC_PAIR_PREFIX + userId + ":" + pairId;
}

function pendingKey (userId, pairId) {
  return SYNC_PENDING_PREFIX + userId + ":" + pairId;
}

async function getLatestSyncPair (userId) {
  let all = await getAllLocalStorage();
  let prefix = SYNC_PAIR_PREFIX + userId + ":";
  return latestValue(all, prefix);
}

async function getLatestPending (userId) {
  let all = await getAllLocalStorage();
  let prefix = SYNC_PENDING_PREFIX + userId + ":";
  return latestValue(all, prefix);
}

function latestValue (all, prefix) {
  let values = Object.keys(all).filter(function (key) {
    return key.startsWith(prefix);
  }).map(function (key) {
    return all[key];
  }).filter(function (value) {
    return value && typeof value === "object";
  });
  values.sort(function (left, right) {
    return (right.updatedAt || 0) - (left.updatedAt || 0);
  });
  return values[0] || null;
}

function sanitizePair (pair) {
  return {
    pairId: pair.pairId,
    chromeRootId: pair.chromeRootId,
    chromeRootTitle: pair.chromeRootTitle,
    appRootBookmarkId: pair.appRootBookmarkId,
    appRootTitle: pair.appRootTitle,
    createdAt: pair.createdAt,
    updatedAt: pair.updatedAt,
    tree: Array.isArray(pair.tree) ? pair.tree : [],
    itemCount: pair.items && typeof pair.items === "object" ? Object.keys(pair.items).length : 0
  };
}

function sanitizePending (pending) {
  return {
    pairId: pending.pairId,
    chromeRootId: pending.chromeRootId,
    chromeRootTitle: pending.chromeRootTitle,
    appRootBookmarkId: pending.appRootBookmarkId,
    appRootTitle: pending.appRootTitle,
    lastError: pending.lastError || null,
    updatedAt: pending.updatedAt
  };
}

function hasBookmarksPermission () {
  return new Promise(function (resolve) {
    chrome.permissions.contains({ permissions: ["bookmarks"] }, function (granted) {
      void chrome.runtime.lastError;
      resolve(Boolean(granted));
    });
  });
}

function getChromeDirectory (id) {
  return new Promise(function (resolve, reject) {
    chrome.bookmarks.getSubTree(id, function (nodes) {
      if (chrome.runtime.lastError || !Array.isArray(nodes) || nodes.length === 0) {
        resolve(null);
        return;
      }
      let node = nodes[0];
      if (!node || typeof node.url === "string" || node.id === "0" || node.unmodifiable || node.folderType === "managed") {
        resolve(null);
        return;
      }
      resolve(node);
    });
  });
}

function getChromeNode (id) {
  return new Promise(function (resolve) {
    chrome.bookmarks.get([String(id)], function (nodes) {
      if (chrome.runtime.lastError || !Array.isArray(nodes) || nodes.length !== 1) {
        resolve(null);
        return;
      }
      resolve(nodes[0] || null);
    });
  });
}

function getChromeChildren (parentId) {
  return new Promise(function (resolve, reject) {
    chrome.bookmarks.getChildren(String(parentId), function (children) {
      if (chrome.runtime.lastError || !Array.isArray(children)) {
        reject(new Error("Chrome 目录已移动或不存在，请重试"));
        return;
      }
      resolve(children);
    });
  });
}

async function assertChromeParentChain (parentId, rootId) {
  let root = await getChromeNode(rootId);
  if (!root || typeof root.url === "string") {
    throw new Error("Chrome 同步目录已移动或不存在，请重试");
  }
  let currentId = String(parentId);
  let visited = new Set();
  while (currentId !== String(rootId)) {
    if (visited.has(currentId)) {
      throw new Error("Chrome 目录层级异常，请重试");
    }
    visited.add(currentId);
    let current = await getChromeNode(currentId);
    if (!current || typeof current.url === "string" || !current.parentId) {
      throw new Error("Chrome 目录已移动或不存在，请重试");
    }
    currentId = String(current.parentId);
  }
}

async function assertChromeNodeAtPosition (chromeId, expectedParentId, rootId, expectFolder) {
  let node = await getChromeNode(chromeId);
  if (!node || String(node.parentId) !== String(expectedParentId)) {
    throw new Error("Chrome 条目已移动或不存在，请重试");
  }
  if (expectFolder === (typeof node.url === "string")) {
    throw new Error("Chrome 条目类型已变化，请重试");
  }
  await assertChromeParentChain(expectedParentId, rootId);
}

async function assertActiveSession (session) {
  let current = await getSessionAccount();
  if (!current || current.userId !== session.userId || current.token !== session.token) {
    throw new Error("登录账号已变化，已停止写入 Chrome 书签，请重新开始同步");
  }
}

async function clearTokenIfCurrent (token) {
  let all = await getAllLocalStorage();
  if (all.token === token) {
    await clearVal("token");
  }
}

function createChromeBookmark (parentId, node) {
  return new Promise(function (resolve, reject) {
    let details = {
      parentId,
      title: typeof node.title === "string" ? node.title : ""
    };
    if (typeof node.url === "string") {
      details.url = node.url;
    }
    chrome.bookmarks.create(details, function (created) {
      if (chrome.runtime.lastError || !created) {
        reject(new Error("写入 Chrome 书签失败：" + details.title));
        return;
      }
      resolve(created);
    });
  });
}

function getAllLocalStorage () {
  return new Promise(function (resolve, reject) {
    chrome.storage.local.get(null, function (values) {
      if (chrome.runtime.lastError) {
        reject(new Error(chrome.runtime.lastError.message));
        return;
      }
      resolve(values || {});
    });
  });
}

/**
 * 通知收藏窗口登录已完成，不向扩展页面暴露 token
 * @param {*} sender
 */
function notifyBookmarkLoginCompleted (sender) {
  if (!sender || !sender.tab || !Number.isInteger(sender.tab.id)) {
    return;
  }
  chrome.runtime.sendMessage({
    code: "bookmarkLoginCompleted",
    receiver: "bookmark",
    data: { tabId: sender.tab.id }
  }, function () {
    // 没有收藏窗口监听时，忽略无效接收端错误。
    void chrome.runtime.lastError;
  });
}

function isTrustedPopupSender (sender) {
  if (!sender || sender.id !== chrome.runtime.id || sender.tab) {
    return false;
  }
  return sender.url === chrome.runtime.getURL("popup/index.html");
}

function isTrustedOptionsSender (sender) {
  if (!sender || sender.id !== chrome.runtime.id || typeof sender.url !== "string") {
    return false;
  }
  return sender.url.split("#")[0].split("?")[0] === chrome.runtime.getURL("options/index.html");
}

function isTrustedLoginContentSender (sender) {
  if (!sender || sender.id !== chrome.runtime.id || !sender.tab || sender.frameId !== 0) {
    return false;
  }
  try {
    // SPA 跳转后 sender.url 仍然可能是文档最初加载的地址。
    let tabUrl = new URL(sender.tab.url);
    return new URL(sender.url).origin === bookmarkOrigin &&
      tabUrl.origin === bookmarkOrigin &&
      tabUrl.pathname.replace(/\/+$/, "") === "/manage/sso/auth";
  } catch (err) {
    return false;
  }
}

/**
 * 设置值
 * @param {*} key 
 * @param {*} val 
 * @returns 
 */
function setVal (key, val) {
  return new Promise((resolve, reject) => {
    chrome.storage.local.set({ [key]: val }, function () {
      if (chrome.runtime.lastError) {
        reject(new Error(chrome.runtime.lastError.message));
        return;
      }
      resolve();
    })
  })
}

/**
 * 获取值
 * @param {*} key 
 * @returns 
 */
function getVal (key) {
  return new Promise((resolve, reject) => {
    chrome.storage.local.get([key], function (res) {
      if (chrome.runtime.lastError) {
        reject(new Error(chrome.runtime.lastError.message));
        return;
      }
      let value = res[key];
      if (key === 'token' && !checkTokenValid(value)) {
        value = null;
      }
      resolve(value);
    })
  })
}

function setSessionVal (key, val) {
  return new Promise((resolve, reject) => {
    chrome.storage.session.set({ [key]: val }, function () {
      if (chrome.runtime.lastError) {
        reject(new Error(chrome.runtime.lastError.message));
        return;
      }
      resolve();
    })
  })
}

function removeSessionVal (key) {
  return new Promise(resolve => {
    chrome.storage.session.remove(key, function () {
      void chrome.runtime.lastError;
      resolve();
    })
  })
}

function clearVal (key) {
  return new Promise((resolve, reject) => {
    chrome.storage.local.remove(key, function () {
      if (chrome.runtime.lastError) {
        reject(new Error(chrome.runtime.lastError.message));
        return;
      }
      resolve();
    })
  })
}

/**
 * 检查token是否有效
 * @param {*} token 
 * @returns 
 */
function checkTokenValid (token) {
  let content = getTokenPayload(token);
  return Boolean(content && typeof content.exp === "number" && Number.isFinite(content.exp) && content.exp > Date.now() / 1000);
}

function getTokenPayload (token) {
  try {
    if (typeof token !== "string") {
      return null;
    }
    let parts = token.trim().split(".");
    if (parts.length !== 3 || !parts[0] || !parts[1] || !parts[2]) {
      return null;
    }
    let base64 = parts[1].replace(/-/g, "+").replace(/_/g, "/");
    base64 += "=".repeat((4 - base64.length % 4) % 4);
    return JSON.parse(atob(base64));
  } catch (err) {
    return null;
  }
}
