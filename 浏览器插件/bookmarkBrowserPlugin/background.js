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
  let syncMessage = data.code === "getSyncState" || data.code === "startSyncPair"
    || data.code === "retrySyncPair" || data.code === "syncNow";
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
      return retrySyncPair(data);
    }
    if (code === "syncNow") {
      return syncNow(data);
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
      pairs: [],
      pendings: [],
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
      pairs: [],
      pendings: [],
      pair: null,
      pending: null
    };
  }

  let profileUuid = await getOrCreateProfileUuid();
  let appDirectories = buildAppDirectories(snapshot.treeData);
  let scopeState = { pairs: await getSyncPairs(session.userId, profileUuid), pendings: await getPendingSyncPairs(session.userId, profileUuid) };
  if (bookmarksPermission) {
    scopeState = await refreshScopeStates(session.userId, profileUuid, appDirectories);
  }
  let pairs = scopeState.pairs.map(sanitizePair);
  let pendings = scopeState.pendings.map(sanitizePending);
  return {
    ok: true,
    authenticated: true,
    bookmarksPermission,
    appDirectories,
    pairs,
    pendings,
    pair: pairs[0] || null,
    pending: pendings[0] || null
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
  let appDirectories = buildAppDirectories(snapshot.treeData);
  let pairs = await getSyncPairs(session.userId, profileUuid);
  let pendings = await getPendingSyncPairs(session.userId, profileUuid);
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
  let conflict = findScopeConflict(pairId, pairs.concat(pendings, [pending]), await getChromeTree(), appDirectories);
  if (conflict) {
    throw new Error(conflict);
  }
  await setVal(pendingKey(session.userId, pairId), pending);
  return mergePair(session, pending);
}

async function retrySyncPair (data) {
  let session = await getSessionAccount();
  if (!session) {
    throw new Error("请先登录签签世界");
  }
  if (!await hasBookmarksPermission()) {
    throw new Error("请先授权访问 Chrome 书签");
  }
  let pairId = data && typeof data.pairId === "string" ? data.pairId : "";
  let pending = await getPendingSyncPair(session.userId, pairId);
  let currentProfileUuid = await getOrCreateProfileUuid();
  if (!pending || pending.profileUuid !== currentProfileUuid) {
    throw new Error("没有可重试的同步请求");
  }
  pending = await refreshPairScope(session, pending, false);
  if (pending.overlapPaused) {
    throw new Error(pending.overlapReason || "同步目录范围重叠，请先移开重叠目录");
  }
  pending.lastError = null;
  pending.updatedAt = Date.now();
  await setVal(syncStateKey(session.userId, pending), pending);
  return mergePair(session, pending);
}

async function syncNow (data) {
  let session = await getSessionAccount();
  if (!session) {
    throw new Error("请先登录签签世界");
  }
  if (!await hasBookmarksPermission()) {
    throw new Error("请先授权访问 Chrome 书签");
  }
  let pairId = data && typeof data.pairId === "string" ? data.pairId : "";
  let pair = await getSyncPair(session.userId, pairId);
  let currentProfileUuid = await getOrCreateProfileUuid();
  if (!pair || pair.profileUuid !== currentProfileUuid) {
    throw new Error("尚未建立可同步的目录对");
  }
  pair = await refreshPairScope(session, pair, true);
  if (pair.overlapPaused) {
    throw new Error(pair.overlapReason || "同步目录范围重叠，请先移开重叠目录");
  }
  try {
    for (let round = 0; round < 4; round++) {
      pair = normalizePairSyncData(pair);
      let result = await syncPairRound(session, pair);
      if (result.completed) {
        return {
          ok: true,
          pair: sanitizePair(result.pair)
        };
      }
      pair = result.pair;
    }
    throw new Error("两端在同步期间持续修改，请停止编辑后重试");
  } catch (err) {
    pair.lastSyncError = err && err.message ? err.message : "同步失败，请重试";
    pair.updatedAt = Date.now();
    await setVal(pairKey(session.userId, pair.pairId), pair);
    throw err;
  }
}

async function syncPairRound (session, pair) {
  let chromeRoot = await getChromeDirectory(pair.chromeRootId);
  if (!chromeRoot) {
    throw new Error("Chrome 同步目录已不存在");
  }
  await reconcilePendingCopies(session, pair, chromeRoot);
  chromeRoot = await getChromeDirectory(pair.chromeRootId);
  if (!chromeRoot) {
    throw new Error("Chrome 同步目录已不存在");
  }

  if (pair.operation && pair.operation.phase === "finalize") {
    return finalizeChromePlan(session, pair, chromeRoot);
  }
  if (pair.operation && pair.operation.phase === "chrome") {
    let resumed = await resumeChromePlan(session, pair, chromeRoot);
    if (resumed.replanned) {
      return { completed: false, pair: resumed.pair };
    }
    return applyChromePlan(session, pair, resumed.operation);
  }
  let operation = await acceptStableAppPlan(session, pair, chromeRoot);
  return applyChromePlan(session, pair, operation);
}

async function acceptStableAppPlan (session, pair, chromeRoot) {
  for (let attempt = 0; attempt < 4; attempt++) {
    let operation = pair.operation;
    let pendingDeletions = operation ? operation.pendingAppDeletions : null;
    let appState = await readAppSyncState(session, pair,
      operation && operation.phase === "app" ? operation.operationId : null);
    let accepted = acceptedOperationFor(appState, operation);
    if (operation && !accepted && appState.revision !== operation.inputRevision) {
      // 未提交的旧输入已过时，明确丢弃后按当前两端状态重新计算。
      operation = null;
      pair.operation = null;
    }
    if (!operation) {
      let appBaseline = cloneJson(pair.appBaseline);
      let chromeBaseline = cloneJson(pair.chromeBaseline);
      let chromeBaselineCompatibility = Boolean(pair.chromeBaselineCompatibility);
      let mapping = buildMappingState(pair, appState.tree, chromeRoot);
      seedCopyAssociations(pair, chromeRoot, mapping);
      let desiredTree = reconcileSyncTrees(pair, appBaseline, chromeBaseline,
        chromeBaselineCompatibility, appState.tree, chromeRoot, mapping, pendingDeletions);
      operation = createSyncOperation(appState.revision, desiredTree, appBaseline, chromeBaseline,
        chromeBaselineCompatibility, chromeRoot);
      operation.pendingAppDeletions = pendingDeletions;
      pair.operation = operation;
    } else if (accepted) {
      rememberAcceptedOperation(operation, accepted);
    }

    if (!accepted) {
      pair.lastSyncError = null;
      pair.updatedAt = Date.now();
      // 操作 id 与原始输入必须在请求前落盘，响应丢失后不能重新生成。
      await setVal(pairKey(session.userId, pair.pairId), pair);
      await assertActiveSession(session);
      await assertPairScopeDisjoint(session, pair);
      let response = await applyAppSyncState(session, pair, operation, []);
      rememberAcceptedOperation(operation, response);
      pair.updatedAt = Date.now();
      await setVal(pairKey(session.userId, pair.pairId), pair);
    }

    let latestState = await readAppSyncState(session, pair, operation.operationId);
    let latestAccepted = acceptedOperationFor(latestState, operation);
    if (!latestAccepted) {
      throw new Error("同步操作状态已变化，请重新同步");
    }
    let liveRoot = await getChromeDirectory(pair.chromeRootId);
    if (!liveRoot) {
      throw new Error("Chrome 同步目录已不存在");
    }
    if (latestState.revision === latestAccepted.revision
        && sameChromeSubtrees(chromeInputSnapshotChildren(operation), liveRoot.children || [])) {
      rememberAcceptedOperation(operation, latestAccepted);
      operation.phase = "chrome";
      operation.chromeApplySnapshot = cloneJson(liveRoot);
      operation.chromeCheckpoint = cloneJson(liveRoot);
      operation.chromeWriteIntent = null;
      pair.operation = operation;
      pair.updatedAt = Date.now();
      await setVal(pairKey(session.userId, pair.pairId), pair);
      return operation;
    }

    // 已接受的应用快照作为应用基线，原始 Chrome 输入作为 Chrome 基线；两者之间
    // 新出现的编辑进入下一次接受，避免把已经接受的浏览器修改再次当作未决输入。
    let mapping = buildMappingState(pair, latestState.tree, liveRoot);
    seedCopyAssociations(pair, liveRoot, mapping);
    let acceptedChromeBaseline = chromeInputSnapshotChildren(operation);
    pendingDeletions = collectPendingAppDeletions(operation, latestState.tree, mapping);
    let desiredTree = reconcileSyncTrees(pair, latestAccepted.tree, acceptedChromeBaseline,
      false, latestState.tree, liveRoot, mapping, pendingDeletions);
    operation = createSyncOperation(latestState.revision, desiredTree, latestAccepted.tree,
      acceptedChromeBaseline, false, liveRoot);
    operation.pendingAppDeletions = pendingDeletions;
    pair.items = mapping.appToChrome;
    pair.operation = operation;
  }
  throw new Error("两端在同步期间持续修改，请稍后重试");
}

async function resumeChromePlan (session, pair, chromeRoot) {
  let operation = pair.operation;
  let state = await readAppSyncState(session, pair, operation.operationId);
  let accepted = acceptedOperationFor(state, operation);
  if (!accepted) {
    throw new Error("同步操作状态已变化，请重新同步");
  }
  rememberAcceptedOperation(operation, accepted);
  operation.phase = "chrome";
  let checkpoint = requireChromeCheckpoint(operation);
  if (operation.chromeWriteIntent) {
    let recovered = await recoverChromeWriteIntent(session, pair, operation, chromeRoot, checkpoint);
    if (!recovered) {
      throw new Error("Chrome 书签在中断写入后状态不明确，已保留两端内容，请重试");
    }
    checkpoint = operation.chromeCheckpoint;
  }
  if (state.revision !== accepted.revision
      || !sameChromeSubtrees(checkpoint.children || [], chromeRoot.children || [])) {
    return replanFromFreshChrome(session, pair, state, accepted, chromeRoot, checkpoint);
  }
  pair.operation = operation;
  pair.updatedAt = Date.now();
  await setVal(pairKey(session.userId, pair.pairId), pair);
  return { replanned: false, operation };
}

async function replanFromFreshChrome (session, pair, state, accepted, chromeRoot, checkpoint) {
  let operation = pair.operation;
  let appBaseline = cloneJson(accepted.tree);
  let mapping = buildMappingState(pair, state.tree, chromeRoot);
  seedCopyAssociations(pair, chromeRoot, mapping);
  let pendingDeletions = collectPendingAppDeletions(operation, state.tree, mapping);
  let desiredTree = reconcileSyncTrees(pair, appBaseline, checkpoint.children || [], false,
    state.tree, chromeRoot, mapping, pendingDeletions);
  let replacement = createSyncOperation(state.revision, desiredTree, appBaseline,
    checkpoint.children || [], false, chromeRoot);
  replacement.pendingAppDeletions = pendingDeletions;
  pair.items = mapping.appToChrome;
  pair.operation = replacement;
  pair.lastSyncError = null;
  pair.updatedAt = Date.now();
  await setVal(pairKey(session.userId, pair.pairId), pair);
  return { replanned: true, pair };
}

function collectPendingAppDeletions (operation, currentTree, mapping) {
  let current = flattenAppTree(currentTree, mapping);
  let pending = new Set(operation.pendingAppDeletions || []);
  [operation.appBaseline, operation.acceptedTree].forEach(function (tree) {
    Object.values(flattenAppTree(tree, mapping)).forEach(function (node) {
      if (!current[node.key]) {
        pending.add(node.appId);
      }
    });
  });
  return Array.from(pending);
}

function createSyncOperation (inputRevision, desiredTree, appBaseline, chromeBaseline, compatibility,
    chromeInputSnapshot) {
  return {
    operationId: crypto.randomUUID(),
    phase: "app",
    inputRevision,
    desiredTree: cloneJson(desiredTree),
    appBaseline: cloneJson(appBaseline),
    chromeBaseline: cloneJson(chromeBaseline),
    chromeBaselineCompatibility: Boolean(compatibility),
    chromeInputSnapshot: cloneJson(chromeInputSnapshot),
    chromeCheckpoint: cloneJson(chromeInputSnapshot),
    chromeWriteIntent: null,
    acceptedRevision: null,
    acceptedTree: null,
    chromeApplySnapshot: null,
    finalizeOperationId: null,
    finalizeInputRevision: null,
    finalizeTree: null,
    finalizeCopyAssociations: null,
    startedAt: Date.now()
  };
}

function chromeInputSnapshotChildren (operation) {
  if (operation && operation.chromeInputSnapshot
      && Array.isArray(operation.chromeInputSnapshot.children)) {
    return operation.chromeInputSnapshot.children;
  }
  return operation && Array.isArray(operation.chromeBaseline) ? operation.chromeBaseline : [];
}

function requireChromeCheckpoint (operation) {
  if (!operation || !operation.chromeCheckpoint
      || operation.chromeCheckpoint.id == null
      || !Array.isArray(operation.chromeCheckpoint.children)) {
    throw new Error("Chrome 同步检查点缺失，已保留两端内容，请重试");
  }
  return operation.chromeCheckpoint;
}

async function beginChromeWrite (session, pair, operation, intent) {
  let checkpoint = requireChromeCheckpoint(operation);
  let liveRoot = await getChromeDirectory(pair.chromeRootId);
  if (!liveRoot) {
    throw new Error("Chrome 同步目录已不存在");
  }
  if (!sameChromeSubtrees(checkpoint.children || [], liveRoot.children || [])) {
    throw new Error("Chrome 书签在同步写入前发生变化，已保留两端内容，请重试");
  }
  operation.chromeWriteIntent = cloneJson(intent);
  pair.operation = operation;
  pair.updatedAt = Date.now();
  await setVal(pairKey(session.userId, pair.pairId), pair);
}

async function finishChromeWrite (session, pair, operation, intent) {
  let checkpoint = requireChromeCheckpoint(operation);
  let liveRoot = await getChromeDirectory(pair.chromeRootId);
  if (!liveRoot) {
    throw new Error("Chrome 同步目录已不存在");
  }
  let expected = expectedChromeAfterIntent(checkpoint, intent, pair);
  if (!sameChromeSubtrees(expected.children || [], liveRoot.children || [])) {
    let difference = firstChromeTreeDifference(expected.children || [], liveRoot.children || []);
    throw new Error("Chrome 写入期间出现新的书签修改（" + intent.kind
      + (difference ? "：" + difference : "") + "），已保留两端内容，请重试");
  }
  operation.chromeCheckpoint = cloneJson(liveRoot);
  operation.chromeWriteIntent = null;
  pair.operation = operation;
  pair.updatedAt = Date.now();
  await setVal(pairKey(session.userId, pair.pairId), pair);
  return liveRoot;
}

async function recoverChromeWriteIntent (session, pair, operation, liveRoot, checkpoint) {
  let intent = operation.chromeWriteIntent;
  let expected = expectedChromeAfterIntent(checkpoint, intent, pair);
  let applied = chromeIntentWasApplied(intent, checkpoint, liveRoot, pair);
  if (applied === null) {
    return false;
  }
  if (applied) {
    // 只把已确认的作者写入并入检查点，其他并行出现的 Chrome 修改留给后续对账。
    operation.chromeCheckpoint = expected;
  }
  operation.chromeWriteIntent = null;
  pair.operation = operation;
  pair.updatedAt = Date.now();
  await setVal(pairKey(session.userId, pair.pairId), pair);
  return true;
}

function chromeIntentWasApplied (intent, checkpoint, liveRoot, pair) {
  let liveNode = null;
  let expectedNode = null;
  if (intent.kind === "update" || intent.kind === "create") {
    liveNode = findChromeNode(liveRoot.children || [], intent.chromeId || chromeIdForCreate(intent, pair));
    let expected = expectedChromeAfterIntent(checkpoint, intent, pair);
    expectedNode = findChromeNode(expected.children || [], intent.chromeId || chromeIdForCreate(intent, pair));
    if (!expectedNode) {
      return null;
    }
    if (!liveNode) {
      return false;
    }
    return chromeNodeFieldsEqual(liveNode.node, expectedNode.node) ? true
      : (chromeNodeFieldsEqual(liveNode.node, findPreviousChromeNode(checkpoint, intent)) ? false : null);
  }
  if (intent.kind === "move") {
    let livePosition = chromeNodePosition(liveRoot, intent.chromeId);
    let checkpointPosition = chromeNodePosition(checkpoint, intent.chromeId);
    if (!livePosition) {
      return false;
    }
    if (!checkpointPosition) {
      return null;
    }
    let expected = expectedChromeAfterIntent(checkpoint, intent, pair);
    let expectedPosition = chromeNodePosition(expected, intent.chromeId);
    if (!expectedPosition) {
      return null;
    }
    if (sameChromePosition(livePosition, expectedPosition)) {
      return true;
    }
    return sameChromePosition(livePosition, checkpointPosition) ? false : null;
  }
  if (intent.kind === "remove") {
    return findChromeNode(liveRoot.children || [], intent.chromeId) ? false : true;
  }
  return null;
}

function chromeIdForCreate (intent, pair) {
  let association = pair.copyAssociations && pair.copyAssociations[String(intent.appId)];
  return association && association.chromeId ? String(association.chromeId) : null;
}

function findPreviousChromeNode (checkpoint, intent) {
  return (findChromeNode(checkpoint.children || [], intent.chromeId) || {}).node || null;
}

function chromeNodeFieldsEqual (first, second) {
  if (!first || !second || (typeof first.url === "string") !== (typeof second.url === "string")) {
    return false;
  }
  if ((typeof first.title === "string" ? first.title : "") !== (typeof second.title === "string" ? second.title : "")) {
    return false;
  }
  if (typeof first.url === "string" && !sameBrowserUrl(first.url, second.url)) {
    return false;
  }
  return true;
}

function chromeNodePosition (root, chromeId) {
  let id = String(chromeId);
  function visit (nodes, parentId) {
    for (let index = 0; index < nodes.length; index++) {
      let node = nodes[index];
      if (String(node.id) === id) {
        return { parentId: String(parentId), index };
      }
      let child = visit(Array.isArray(node.children) ? node.children : [], String(node.id));
      if (child) {
        return child;
      }
    }
    return null;
  }
  return visit(Array.isArray(root.children) ? root.children : [], String(root.id));
}

function sameChromePosition (first, second) {
  return first && second && first.parentId === second.parentId && first.index === second.index;
}

function firstChromeTreeDifference (expectedNodes, liveNodes) {
  if (expectedNodes.length !== liveNodes.length) {
    return "数量 " + expectedNodes.length + "/" + liveNodes.length;
  }
  for (let index = 0; index < expectedNodes.length; index++) {
    let expected = expectedNodes[index];
    let live = liveNodes[index];
    if (String(expected.id) !== String(live.id)) {
      return "位置 " + index + " id " + expected.id + "/" + live.id;
    }
    if ((typeof expected.title === "string" ? expected.title : "")
        !== (typeof live.title === "string" ? live.title : "")) {
      return "标题 " + expected.title + "/" + live.title;
    }
    if ((typeof expected.url === "string") !== (typeof live.url === "string")) {
      return "类型 " + expected.id;
    }
    if (typeof expected.url === "string" && !sameBrowserUrl(expected.url, live.url)) {
      return "网址 " + expected.url + "/" + live.url;
    }
    let childDifference = firstChromeTreeDifference(expected.children || [], live.children || []);
    if (childDifference) {
      return expected.id + "." + childDifference;
    }
  }
  return null;
}

function expectedChromeAfterIntent (checkpoint, intent, pair) {
  let root = cloneJson(checkpoint);
  if (!intent || typeof intent.kind !== "string") {
    throw new Error("Chrome 同步写入检查点无效，已保留两端内容，请重试");
  }
  if (intent.kind === "update") {
    let found = findChromeNode(root.children || [], intent.chromeId);
    if (!found) {
      throw new Error("Chrome 待更新条目已不存在，请重试");
    }
    found.node.title = typeof intent.title === "string" ? intent.title : "";
    if (typeof intent.url === "string") {
      found.node.url = intent.url;
      delete found.node.children;
    }
    return root;
  }
  if (intent.kind === "move") {
    let removed = removeChromeNodeFromList(root.children || [], intent.chromeId);
    if (!removed) {
      throw new Error("Chrome 待移动条目已不存在，请重试");
    }
    insertChromeNodeAt(root, intent.parentId, removed.node, intent.index);
    return root;
  }
  if (intent.kind === "remove") {
    let removed = removeChromeNodeFromList(root.children || [], intent.chromeId);
    if (!removed) {
      throw new Error("Chrome 待删除条目已不存在，请重试");
    }
    return root;
  }
  if (intent.kind === "create") {
    let association = pair.copyAssociations[String(intent.appId)];
    let chromeId = intent.chromeId || (association && association.chromeId);
    if (!chromeId) {
      throw new Error("Chrome 新建条目对应关系尚未确认，请重试");
    }
    let node = { id: String(chromeId), title: typeof intent.title === "string" ? intent.title : "" };
    if (typeof intent.url === "string") {
      node.url = intent.url;
    } else {
      node.children = [];
    }
    insertChromeNodeAt(root, intent.parentId, node, intent.index);
    return root;
  }
  throw new Error("Chrome 同步写入类型无效，请重试");
}

function findChromeNode (nodes, chromeId) {
  let id = String(chromeId);
  for (let index = 0; index < nodes.length; index++) {
    let node = nodes[index];
    if (String(node.id) === id) {
      return { node, list: nodes, index };
    }
    let child = findChromeNode(Array.isArray(node.children) ? node.children : [], id);
    if (child) {
      return child;
    }
  }
  return null;
}

function removeChromeNodeFromList (nodes, chromeId) {
  let id = String(chromeId);
  for (let index = 0; index < nodes.length; index++) {
    if (String(nodes[index].id) === id) {
      return { node: nodes.splice(index, 1)[0], index };
    }
    let child = removeChromeNodeFromList(Array.isArray(nodes[index].children)
      ? nodes[index].children : [], id);
    if (child) {
      return child;
    }
  }
  return null;
}

function insertChromeNodeAt (root, parentId, node, index) {
  let parent = String(parentId) === String(root.id)
    ? root
    : (findChromeNode(root.children || [], parentId) || {}).node;
  if (!parent || typeof parent.url === "string") {
    throw new Error("Chrome 目标目录已不存在，请重试");
  }
  if (!Array.isArray(parent.children)) {
    parent.children = [];
  }
  let target = Number.isInteger(index) ? Math.max(0, Math.min(index, parent.children.length)) : parent.children.length;
  parent.children.splice(target, 0, node);
}

function acceptedOperationFor (state, operation) {
  if (!operation || !state || !state.acceptedOperation) {
    return null;
  }
  let accepted = state.acceptedOperation;
  if (accepted.operationId !== operation.operationId || typeof accepted.revision !== "string"
      || !Array.isArray(accepted.tree)) {
    return null;
  }
  return accepted;
}

function rememberAcceptedOperation (operation, accepted) {
  operation.phase = "app";
  operation.acceptedRevision = accepted.revision;
  operation.acceptedTree = cloneJson(accepted.tree);
}

async function applyChromePlan (session, pair, operation) {
  let desiredTree = cloneJson(operation.acceptedTree);
  let chromeRoot = await getChromeDirectory(pair.chromeRootId);
  if (!chromeRoot) {
    throw new Error("Chrome 同步目录已不存在");
  }
  let checkpoint = requireChromeCheckpoint(operation);
  if (!sameChromeSubtrees(checkpoint.children || [], chromeRoot.children || [])) {
    throw new Error("Chrome 书签在同步写入前发生变化，已保留两端内容，请重试");
  }
  let responseMapping = buildMappingState(pair, desiredTree, chromeRoot);
  seedCopyAssociations(pair, chromeRoot, responseMapping);
  await assertPairScopeDisjoint(session, pair);
  await reconcileChromeByServerResult(session, pair, desiredTree, pair.chromeRootId,
    chromeRoot, responseMapping, operation);
  await assertActiveSession(session);

  let movedRoot = await waitForChromeTree(pair.chromeRootId, desiredTree);
  if (!movedRoot) {
    throw new Error("Chrome 同步目录已不存在");
  }
  await moveChromeByDesiredTree(session, pair, operation, desiredTree, pair.chromeRootId,
    movedRoot, responseMapping);
  await assertActiveSession(session);

  await removeObsoleteChromeNodes(session, pair, operation, desiredTree, pair.chromeRootId);
  await assertActiveSession(session);
  await orderChromeByDesiredTree(session, pair, operation, desiredTree, pair.chromeRootId);
  await assertActiveSession(session);

  let finalChrome = await waitForChromeTree(pair.chromeRootId, desiredTree);
  if (!finalChrome || !sameChromeTreeWithAppTree(finalChrome.children || [], desiredTree)) {
    throw new Error("Chrome 书签未达到同步结果，请重试");
  }
  let finalCheckpoint = requireChromeCheckpoint(operation);
  if (!sameChromeSubtrees(finalCheckpoint.children || [], finalChrome.children || [])) {
    throw new Error("Chrome 书签在同步写入后发生变化，已保留两端内容，请重试");
  }
  seedCopyAssociations(pair, finalChrome, responseMapping);
  let associations = buildCopyAssociationBodies(pair, finalChrome);
  operation.phase = "finalize";
  operation.finalizeOperationId = operation.finalizeOperationId || crypto.randomUUID();
  operation.finalizeInputRevision = operation.acceptedRevision;
  operation.finalizeTree = cloneJson(desiredTree);
  operation.finalizeCopyAssociations = cloneJson(associations);
  pair.operation = operation;
  pair.updatedAt = Date.now();
  await setVal(pairKey(session.userId, pair.pairId), pair);
  return finalizeChromePlan(session, pair, finalChrome);
}

async function finalizeChromePlan (session, pair, finalChrome) {
  let operation = pair.operation;
  requireChromeCheckpoint(operation);
  let state = await readAppSyncState(session, pair, operation.finalizeOperationId);
  let accepted = acceptedOperationFor(state, { operationId: operation.finalizeOperationId });
  if (!accepted && state.revision !== operation.finalizeInputRevision) {
    return replanAfterFinalizeStale(session, pair, state);
  }
  if (!accepted) {
    let finalizeOperation = {
      operationId: operation.finalizeOperationId,
      revision: operation.finalizeInputRevision,
      tree: operation.finalizeTree,
      copyAssociations: operation.finalizeCopyAssociations || []
    };
    let response = await applyAppSyncState(session, pair, finalizeOperation,
      finalizeOperation.copyAssociations);
    accepted = response;
  }

  let latestState = await readAppSyncState(session, pair, operation.finalizeOperationId);
  let latestAccepted = acceptedOperationFor(latestState, { operationId: operation.finalizeOperationId });
  if (!latestAccepted) {
    throw new Error("同步操作状态已变化，请重新同步");
  }
  let finalRoot = await waitForChromeTree(pair.chromeRootId, latestAccepted.tree);
  if (!finalRoot || !sameChromeTreeWithAppTree(finalRoot.children || [], latestAccepted.tree)) {
    return replanAfterFinalizeStale(session, pair, latestState, latestAccepted);
  }
  if (latestState.revision !== latestAccepted.revision) {
    let checkpoint = requireChromeCheckpoint(operation);
    pair.appBaseline = cloneJson(latestAccepted.tree);
    pair.chromeBaseline = cloneJson(checkpoint.children || []);
    pair.chromeBaselineCompatibility = false;
    pair.tree = cloneJson(latestAccepted.tree);
    pair.revision = latestAccepted.revision;
    pair.items = itemsFromAppTree(latestAccepted.tree);
    pair.copyAssociations = {};
    pair.operation = null;
    pair.updatedAt = Date.now();
    await setVal(pairKey(session.userId, pair.pairId), pair);
    return { completed: false, pair };
  }

  let completed = Object.assign({}, pair, {
    appBaseline: cloneJson(latestAccepted.tree),
    chromeBaseline: cloneJson(requireChromeCheckpoint(operation).children || []),
    chromeBaselineCompatibility: false,
    tree: cloneJson(latestAccepted.tree),
    revision: latestAccepted.revision,
    items: itemsFromAppTree(latestAccepted.tree),
    copyAssociations: {},
    operation: null,
    lastSyncError: null,
    lastSyncedAt: Date.now(),
    updatedAt: Date.now()
  });
  await setVal(pairKey(session.userId, completed.pairId), completed);
  return { completed: true, pair: completed };
}

async function replanAfterFinalizeStale (session, pair, state, accepted) {
  let appBaseline = accepted ? accepted.tree : pair.operation.acceptedTree;
  let checkpoint = requireChromeCheckpoint(pair.operation);
  pair.appBaseline = cloneJson(appBaseline);
  pair.chromeBaseline = cloneJson(checkpoint.children || []);
  pair.chromeBaselineCompatibility = false;
  pair.tree = cloneJson(appBaseline);
  pair.items = itemsFromAppTree(appBaseline);
  pair.operation = null;
  pair.lastSyncError = null;
  pair.updatedAt = Date.now();
  await setVal(pairKey(session.userId, pair.pairId), pair);
  return { completed: false, pair };
}

async function readAppSyncState (session, pair, operationId) {
  let query = "?pairId=" + encodeURIComponent(pair.pairId)
    + "&profileUuid=" + encodeURIComponent(pair.profileUuid);
  if (typeof operationId === "string" && UUID_PATTERN.test(operationId)) {
    query += "&operationId=" + encodeURIComponent(operationId);
  }
  let response = await requestJson(bookmarkHost + "/bookmark/api/bookmark/sync/state" + query, {
    method: "GET",
    headers: {
      "jwt-token": session.token
    }
  });
  if (response.code === -1) {
    await clearTokenIfCurrent(session.token);
    throw new Error("登录已失效，请重新登录");
  }
  if (response.code !== 1 || !response.data || typeof response.data.revision !== "string"
      || !Array.isArray(response.data.tree)) {
    throw new Error(response.message || "读取应用同步状态失败，请重试");
  }
  return response.data;
}

async function applyAppSyncState (session, pair, operation, copyAssociations) {
  let body = {
    pairId: pair.pairId,
    profileUuid: pair.profileUuid,
    revision: operation.revision || operation.inputRevision,
    operationId: operation.operationId,
    tree: operation.tree || operation.desiredTree
  };
  if (Array.isArray(copyAssociations) && copyAssociations.length > 0) {
    body.copyAssociations = copyAssociations;
  }
  let response = await requestJson(bookmarkHost + "/bookmark/api/bookmark/sync/apply", {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "jwt-token": session.token
    },
    body: JSON.stringify(body)
  });
  if (response.code === -1) {
    await clearTokenIfCurrent(session.token);
    throw new Error("登录已失效，请重新登录");
  }
  if (response.code !== 1 || !response.data || typeof response.data.revision !== "string"
      || !Array.isArray(response.data.tree)) {
    throw new Error(response.message || "应用同步写入失败，请重试");
  }
  return response.data;
}

function normalizePairSyncData (pair) {
  if (!pair.items || typeof pair.items !== "object") {
    pair.items = {};
  }
  if (!pair.copyAssociations || typeof pair.copyAssociations !== "object") {
    pair.copyAssociations = {};
  }
  if (!Array.isArray(pair.tree)) {
    pair.tree = [];
  }
  if (!Object.prototype.hasOwnProperty.call(pair, "inFlight")) {
    pair.inFlight = null;
  }
  if (!Array.isArray(pair.appBaseline)) {
    pair.appBaseline = hydrateAppTreeWithItems(pair.tree, pair.items);
    pair.chromeBaselineCompatibility = true;
  }
  if (!Array.isArray(pair.chromeBaseline)) {
    let mapping = buildMappingState(pair, pair.appBaseline, null);
    pair.chromeBaseline = buildChromeBaselineFromApp(pair.appBaseline, mapping);
    pair.chromeBaselineCompatibility = true;
  }
  if (pair.operation) {
    if (!UUID_PATTERN.test(String(pair.operation.operationId || ""))) {
      // 旧版检查点无法证明是否已在服务端提交，明确放弃后重新计算。
      pair.operation = null;
    } else {
      if (!Array.isArray(pair.operation.appBaseline)) {
        pair.operation.appBaseline = cloneJson(pair.appBaseline);
      }
      if (!Array.isArray(pair.operation.chromeBaseline)) {
        pair.operation.chromeBaseline = cloneJson(pair.chromeBaseline);
        pair.operation.chromeBaselineCompatibility = Boolean(pair.chromeBaselineCompatibility);
      }
      if (!pair.operation.chromeInputSnapshot || !Array.isArray(pair.operation.chromeInputSnapshot.children)) {
        pair.operation.chromeInputSnapshot = {
          id: pair.chromeRootId,
          title: pair.chromeRootTitle || "",
          children: cloneJson(pair.operation.chromeBaseline)
        };
      }
      if (!pair.operation.chromeCheckpoint
          || pair.operation.chromeCheckpoint.id == null
          || !Array.isArray(pair.operation.chromeCheckpoint.children)) {
        // 仅 app 阶段尚未写 Chrome，可以从原始输入安全建立检查点。chrome/finalize
        // 阶段缺失时保留空值，由恢复流程报可恢复错误，绝不把缺失根目录当作空树。
        if (pair.operation.phase !== "chrome" && pair.operation.phase !== "finalize") {
          pair.operation.chromeCheckpoint = cloneJson(pair.operation.chromeInputSnapshot);
        }
      }
      if (!Object.prototype.hasOwnProperty.call(pair.operation, "chromeWriteIntent")) {
        pair.operation.chromeWriteIntent = null;
      }
      if (!Array.isArray(pair.operation.desiredTree) && !Array.isArray(pair.operation.acceptedTree)) {
        pair.operation = null;
      } else if (pair.operation.finalizeOperationId
          && !UUID_PATTERN.test(String(pair.operation.finalizeOperationId))) {
        pair.operation.finalizeOperationId = null;
      }
      if (pair.operation) {
        pair.operation.phase = pair.operation.phase === "chrome" || pair.operation.phase === "finalize"
          ? pair.operation.phase : "app";
      }
    }
  }
  return pair;
}

function hydrateAppTreeWithItems (nodes, items) {
  return (Array.isArray(nodes) ? nodes : []).map(function (node) {
    let result = {
      appId: node.appId,
      chromeId: node.chromeId || (node.appId && items[String(node.appId)]) || null,
      title: typeof node.title === "string" ? node.title : ""
    };
    if (typeof node.url === "string") {
      result.url = node.url;
    } else {
      result.children = hydrateAppTreeWithItems(node.children, items);
    }
    return result;
  });
}

function buildChromeBaselineFromApp (nodes, mapping) {
  let result = [];
  (Array.isArray(nodes) ? nodes : []).forEach(function (node) {
    let chromeId = (node.appId && mapping.appToChrome[String(node.appId)]) || node.chromeId;
    if (!chromeId) {
      return;
    }
    let chromeNode = {
      id: String(chromeId),
      title: typeof node.title === "string" ? node.title : ""
    };
    if (typeof node.url === "string") {
      chromeNode.url = node.url;
    } else {
      chromeNode.children = buildChromeBaselineFromApp(node.children, mapping);
    }
    result.push(chromeNode);
  });
  return result;
}

function buildMappingState (pair, appTree, chromeRoot) {
  let mapping = {
    appToChrome: {},
    chromeToApp: {}
  };
  let items = pair.items && typeof pair.items === "object" ? pair.items : {};
  Object.keys(items).forEach(function (appId) {
    addMapping(mapping, appId, items[appId]);
  });
  let associations = pair.copyAssociations && typeof pair.copyAssociations === "object"
    ? pair.copyAssociations : {};
  Object.keys(associations).forEach(function (appId) {
    let association = associations[appId];
    if (association && association.chromeId) {
      addMapping(mapping, appId, association.chromeId);
    }
  });
  visitAppTreeMappings(pair.operation && pair.operation.acceptedTree, mapping);
  visitAppTreeMappings(appTree, mapping);
  if (chromeRoot) {
    visitChromeMappings(chromeRoot, mapping);
  }
  return mapping;
}

function visitAppTreeMappings (nodes, mapping) {
  (Array.isArray(nodes) ? nodes : []).forEach(function (node) {
    if (node && node.appId && node.chromeId) {
      addMapping(mapping, node.appId, node.chromeId);
    }
    visitAppTreeMappings(node && node.children, mapping);
  });
}

function visitChromeMappings (node, mapping) {
  let chromeId = String(node.id);
  if (mapping.chromeToApp[chromeId]) {
    mapping.appToChrome[String(mapping.chromeToApp[chromeId])] = chromeId;
  }
  (Array.isArray(node.children) ? node.children : []).forEach(function (child) {
    visitChromeMappings(child, mapping);
  });
}

function addMapping (mapping, appId, chromeId) {
  if (appId == null || chromeId == null) {
    return;
  }
  let appKey = String(appId);
  let chromeKey = String(chromeId);
  let existingChrome = mapping.appToChrome[appKey];
  let existingApp = mapping.chromeToApp[chromeKey];
  if (existingChrome && existingChrome !== chromeKey) {
    throw new Error("应用书签映射冲突，请重试");
  }
  if (existingApp && existingApp !== appKey) {
    throw new Error("Chrome 书签映射冲突，请重试");
  }
  mapping.appToChrome[appKey] = chromeKey;
  mapping.chromeToApp[chromeKey] = appKey;
}

function itemsFromAppTree (nodes) {
  let items = {};
  function visit (children) {
    (Array.isArray(children) ? children : []).forEach(function (node) {
      if (node && node.appId != null && node.chromeId) {
        items[String(node.appId)] = String(node.chromeId);
      }
      visit(node && node.children);
    });
  }
  visit(nodes);
  return items;
}

function flattenAppTree (nodes, mapping) {
  let result = {};
  function visit (children, parentKey) {
    (Array.isArray(children) ? children : []).forEach(function (node, index) {
      if (!node || !Number.isInteger(node.appId)) {
        throw new Error("应用侧同步树数据无效");
      }
      let chromeId = mapping.appToChrome[String(node.appId)] || node.chromeId || null;
      let key = chromeId ? "m:" + chromeId : "a:" + node.appId;
      if (result[key]) {
        throw new Error("应用侧同步树存在重复映射");
      }
      let item = {
        key,
        appId: node.appId,
        chromeId,
        title: typeof node.title === "string" ? node.title : "",
        url: typeof node.url === "string" ? node.url : null,
        folder: typeof node.url !== "string",
        parentKey,
        order: index
      };
      result[key] = item;
      visit(node.children, key);
    });
  }
  visit(nodes, null);
  return result;
}

function flattenChromeTree (nodes, mapping) {
  let result = {};
  function visit (children, parentKey) {
    (Array.isArray(children) ? children : []).forEach(function (node, index) {
      if (!node || node.id == null) {
        throw new Error("Chrome 同步树数据无效");
      }
      let chromeId = String(node.id);
      let appId = mapping.chromeToApp[chromeId] || null;
      let key = appId ? "m:" + chromeId : "c:" + chromeId;
      if (result[key]) {
        throw new Error("Chrome 同步树存在重复映射");
      }
      let item = {
        key,
        appId,
        chromeId,
        title: typeof node.title === "string" ? node.title : "",
        url: typeof node.url === "string" ? node.url : null,
        folder: typeof node.url !== "string",
        parentKey,
        order: index
      };
      result[key] = item;
      visit(node.children, key);
    });
  }
  visit(nodes, null);
  return result;
}

function childrenByParent (nodes) {
  let result = new Map();
  Object.keys(nodes).forEach(function (key) {
    let node = nodes[key];
    let parentKey = node.parentKey == null ? "__root__" : node.parentKey;
    if (!result.has(parentKey)) {
      result.set(parentKey, []);
    }
    result.get(parentKey).push(node);
  });
  result.forEach(function (children) {
    children.sort(function (left, right) {
      return left.order - right.order;
    });
  });
  return result;
}

function orderChanged (currentList, baselineList) {
  let currentKeys = currentList.map(function (node) { return node.key; });
  let baselineKeys = baselineList.map(function (node) { return node.key; });
  let common = new Set(baselineKeys.filter(function (key) {
    return currentKeys.indexOf(key) >= 0;
  }));
  if (common.size < 2) {
    return false;
  }
  let filteredCurrent = currentKeys.filter(function (key) { return common.has(key); });
  let filteredBaseline = baselineKeys.filter(function (key) { return common.has(key); });
  return filteredCurrent.join("\u0000") !== filteredBaseline.join("\u0000");
}

function sameField (field, value, baseline, chromeCompatibility) {
  if (value === baseline) {
    return true;
  }
  if (field === "url" && chromeCompatibility && typeof value === "string" && typeof baseline === "string") {
    return sameBrowserUrl(value, baseline);
  }
  return false;
}

function mergedField (field, appNode, chromeNode, appBase, chromeBase, chromeCompatibility) {
  if (!appNode) {
    return chromeNode[field];
  }
  if (!chromeNode) {
    return appNode[field];
  }
  let chromeChanged = !sameField(field, chromeNode[field], chromeBase ? chromeBase[field] : undefined,
    chromeCompatibility);
  // Chrome 原始输入在应用提交前已经落盘。两侧同字段都变化时，应用提交会让这份
  // Chrome 输入成为更晚接受的值；重放时它已作为 Chrome 基线，不会再次胜出。
  return chromeChanged ? chromeNode[field] : appNode[field];
}

function chooseParent (appNode, chromeNode, appBase, chromeBase) {
  if (!appNode) {
    return chromeNode.parentKey;
  }
  if (!chromeNode) {
    return appNode.parentKey;
  }
  let chromeChanged = chromeNode.parentKey !== (chromeBase ? chromeBase.parentKey : null);
  return chromeChanged ? chromeNode.parentKey : appNode.parentKey;
}

function reconcileSyncTrees (pair, appBaselineTree, chromeBaselineTree, chromeCompatibility,
    appCurrentTree, chromeRoot, mapping, pendingAppDeletions) {
  let appCurrent = flattenAppTree(appCurrentTree, mapping);
  let chromeCurrent = flattenChromeTree(chromeRoot.children || [], mapping);
  let appBaseline = flattenAppTree(appBaselineTree, mapping);
  let chromeBaseline = flattenChromeTree(chromeBaselineTree, mapping);
  let appCurrentChildren = childrenByParent(appCurrent);
  let chromeCurrentChildren = childrenByParent(chromeCurrent);
  let appBaselineChildren = childrenByParent(appBaseline);
  let chromeBaselineChildren = childrenByParent(chromeBaseline);
  let baselineKeys = new Set(Object.keys(appBaseline).concat(Object.keys(chromeBaseline)));
  let deletedKeys = new Set();
  baselineKeys.forEach(function (key) {
    // 删除只能由“同一侧曾经存在、现在不存在”证明。另一侧尚未投影的新增或
    // 已接受但等待复制到 Chrome 的条目不能因当前侧缺席而被误删。
    if ((appBaseline[key] && !appCurrent[key]) || (chromeBaseline[key] && !chromeCurrent[key])) {
      deletedKeys.add(key);
    }
  });
  // 已接受但还没有写到 Chrome 的应用侧删除，重新对账时仍应传播。
  (pendingAppDeletions || []).forEach(function (appId) {
    let chromeId = mapping.appToChrome[String(appId)];
    let key = chromeId ? "m:" + chromeId : "a:" + appId;
    if (!appCurrent[key]) {
      deletedKeys.add(key);
    }
  });

  let currentKeys = new Set(Object.keys(appCurrent).concat(Object.keys(chromeCurrent)));
  let merged = {};
  currentKeys.forEach(function (key) {
    if (deletedKeys.has(key)) {
      return;
    }
    let appNode = appCurrent[key] || null;
    let chromeNode = chromeCurrent[key] || null;
    if (appNode && chromeNode && appNode.folder !== chromeNode.folder) {
      throw new Error("同一书签在两端类型不同，请先修正后重试");
    }
    let appBase = appBaseline[key] || null;
    let chromeBase = chromeBaseline[key] || null;
    let folder = appNode ? appNode.folder : chromeNode.folder;
    let node = {
      key,
      appId: appNode ? appNode.appId : chromeNode.appId,
      chromeId: appNode && appNode.chromeId ? appNode.chromeId : (chromeNode ? chromeNode.chromeId : null),
      title: mergedField("title", appNode, chromeNode, appBase, chromeBase, chromeCompatibility),
      url: folder ? null : mergedField("url", appNode, chromeNode, appBase, chromeBase, chromeCompatibility),
      folder,
      parentKey: chooseParent(appNode, chromeNode, appBase, chromeBase),
      appParentKey: appNode ? appNode.parentKey : null,
      chromeParentKey: chromeNode ? chromeNode.parentKey : null,
      order: appNode ? appNode.order : chromeNode.order
    };
    merged[key] = node;
  });

  fixMergedParents(merged);
  let childKeys = chooseMergedOrders(merged, appCurrentChildren, chromeCurrentChildren,
    appBaselineChildren, chromeBaselineChildren);
  return buildDesiredAppTree(merged, childKeys);
}

function fixMergedParents (merged) {
  let changed = true;
  while (changed) {
    changed = false;
    Object.keys(merged).forEach(function (key) {
      let node = merged[key];
      if (node.parentKey == null || merged[node.parentKey]) {
        return;
      }
      let alternatives = [node.appParentKey, node.chromeParentKey];
      let replacement = alternatives.find(function (parentKey) {
        return parentKey == null || Boolean(merged[parentKey]);
      });
      if (replacement !== undefined) {
        node.parentKey = replacement;
      } else {
        delete merged[key];
        changed = true;
      }
    });
  }
}

function chooseMergedOrders (merged, appCurrentChildren, chromeCurrentChildren,
    appBaselineChildren, chromeBaselineChildren) {
  let byParent = {};
  Object.keys(merged).forEach(function (key) {
    let parentKey = merged[key].parentKey == null ? "__root__" : merged[key].parentKey;
    if (!byParent[parentKey]) {
      byParent[parentKey] = [];
    }
    byParent[parentKey].push(key);
  });
  let result = {};
  Object.keys(byParent).forEach(function (parentKey) {
    let desiredKeys = byParent[parentKey];
    let appList = (appCurrentChildren.get(parentKey) || []).filter(function (node) {
      return desiredKeys.indexOf(node.key) >= 0;
    });
    let chromeList = (chromeCurrentChildren.get(parentKey) || []).filter(function (node) {
      return desiredKeys.indexOf(node.key) >= 0;
    });
    let appBaselineList = (appBaselineChildren.get(parentKey) || []).filter(function (node) {
      return desiredKeys.indexOf(node.key) >= 0;
    });
    let chromeBaselineList = (chromeBaselineChildren.get(parentKey) || []).filter(function (node) {
      return desiredKeys.indexOf(node.key) >= 0;
    });
    // 两端分别与自己的基线比较；新增条目已经从 orderChanged 的共同集合中排除。
    let appReordered = orderChanged(appList, appBaselineList);
    let chromeReordered = orderChanged(chromeList, chromeBaselineList);
    let preferred;
    if (chromeReordered) {
      preferred = chromeList;
    } else if (appReordered) {
      preferred = appList;
    } else {
      preferred = appList.length >= chromeList.length ? appList : chromeList;
    }
    let ordered = [];
    preferred.concat(appList, chromeList).forEach(function (node) {
      if (ordered.indexOf(node.key) < 0) {
        ordered.push(node.key);
      }
    });
    desiredKeys.filter(function (key) {
      return ordered.indexOf(key) < 0;
    }).sort().forEach(function (key) {
      ordered.push(key);
    });
    result[parentKey] = ordered;
  });
  return result;
}

function buildDesiredAppTree (merged, childKeys) {
  let visiting = new Set();
  let visited = new Set();
  function build (key) {
    if (visiting.has(key)) {
      throw new Error("两端移动产生了循环目录，请调整后重试");
    }
    if (visited.has(key)) {
      throw new Error("同步目录树存在重复节点，请重试");
    }
    visiting.add(key);
    visited.add(key);
    let node = merged[key];
    let result = {
      title: node.title
    };
    if (node.appId != null) {
      result.appId = node.appId;
    }
    if (node.chromeId) {
      result.chromeId = node.chromeId;
    }
    if (node.folder) {
      result.children = (childKeys[key] || []).map(build);
    } else {
      result.url = node.url;
    }
    visiting.delete(key);
    return result;
  }
  let roots = (childKeys.__root__ || []).map(build);
  if (visited.size !== Object.keys(merged).length) {
    throw new Error("同步目录树存在无法挂载的节点，请重试");
  }
  return roots;
}

function seedCopyAssociations (pair, chromeRoot, mapping) {
  let index = indexChromeSubtree(chromeRoot);
  Object.keys(mapping.appToChrome).forEach(function (appId) {
    let chromeId = mapping.appToChrome[appId];
    let parentId = index.parents.get(String(chromeId));
    if (parentId) {
      pair.copyAssociations[appId] = {
        chromeId: String(chromeId),
        chromeParentId: String(parentId)
      };
    }
  });
}

function sameChromeSubtrees (left, right) {
  return JSON.stringify(chromeTreeSignature(left || [])) === JSON.stringify(chromeTreeSignature(right || []));
}

function chromeTreeSignature (nodes) {
  return (Array.isArray(nodes) ? nodes : []).map(function (node) {
    return {
      id: String(node.id),
      title: typeof node.title === "string" ? node.title : "",
      url: typeof node.url === "string" ? normalizedBrowserUrl(node.url) : null,
      children: chromeTreeSignature(node.children)
    };
  });
}

function normalizedBrowserUrl (url) {
  try {
    return new URL(url).href;
  } catch (err) {
    return url;
  }
}

async function reconcileChromeByServerResult (session, pair, nodes, parentId, chromeRoot, mapping, operation) {
  // 保留输入快照不变，后续删除阶段只允许删除快照内明确存在且已不在计划中的条目。
  let index = indexChromeSubtree(cloneJson(chromeRoot));

  async function visit (desiredNodes, currentParentId) {
    for (let node of desiredNodes) {
      await assertActiveSession(session);
      let chromeId = node.chromeId ? String(node.chromeId) : null;
      if (!chromeId && node.appId != null) {
        chromeId = mapping.appToChrome[String(node.appId)] || null;
      }
      let isFolder = node.url == null;
      if (chromeId) {
        // 映射条目可能仍在旧父目录，必须从整个同步根内解析，后续再统一移动。
        let chromeNode = index.nodes.get(chromeId);
        if (!chromeNode || isFolder === (typeof chromeNode.url === "string")) {
          throw new Error("应用返回的 Chrome 条目已移动、删除或类型变化，请重试");
        }
        node.chromeId = chromeId;
      } else {
        await assertChromeParentChain(currentParentId, pair.chromeRootId);
        let parentNode = index.nodes.get(String(currentParentId));
        if (!parentNode || typeof parentNode.url === "string") {
          throw new Error("Chrome 目标目录已移动或不存在，请重试");
        }
        chromeId = String(await createChromeCopyWithIntent(session, pair, currentParentId, node, operation));
        node.chromeId = chromeId;
        addMapping(mapping, node.appId, chromeId);
        let createdNode = { id: chromeId, parentId: String(currentParentId), title: node.title };
        if (typeof node.url === "string") {
          createdNode.url = node.url;
        } else {
          createdNode.children = [];
        }
        parentNode.children = Array.isArray(parentNode.children) ? parentNode.children : [];
        parentNode.children.push(createdNode);
        index.nodes.set(chromeId, createdNode);
        index.parents.set(chromeId, String(currentParentId));
      }
      if (Array.isArray(node.children) && node.children.length > 0) {
        await assertActiveSession(session);
        await visit(node.children, chromeId);
      }
    }
  }

  await visit(nodes, parentId);
}

async function moveChromeByDesiredTree (session, pair, operation, nodes, rootId, chromeRoot, mapping) {
  function visit (desiredNodes, parentId) {
    return desiredNodes.reduce(function (promise, node) {
      return promise.then(async function () {
        let chromeId = node.chromeId ? String(node.chromeId) : mapping.appToChrome[String(node.appId)];
        let currentNode = chromeId ? await getChromeNodeStable(chromeId) : null;
        if (!currentNode) {
          throw new Error("期望同步的 Chrome 条目已不在所选目录内，请重试");
        }
        await assertChromeParentChain(currentNode.parentId, rootId);
        if (currentNode.title !== node.title
            || (typeof node.url === "string" && !sameBrowserUrl(currentNode.url, node.url))) {
          let intent = {
            kind: "update",
            chromeId: String(chromeId),
            title: node.title,
            url: typeof node.url === "string" ? node.url : null
          };
          await beginChromeWrite(session, pair, operation, intent);
          await updateChromeNode(chromeId, node);
          await finishChromeWrite(session, pair, operation, intent);
        }
        if (String(currentNode.parentId) !== String(parentId)) {
          await assertChromeParentChain(parentId, rootId);
          let intent = { kind: "move", chromeId: String(chromeId), parentId: String(parentId), index: null };
          await beginChromeWrite(session, pair, operation, intent);
          await moveChromeNode(chromeId, parentId);
          await finishChromeWrite(session, pair, operation, intent);
        }
        if (Array.isArray(node.children) && node.children.length > 0) {
          await visit(node.children, chromeId);
        }
      });
    }, Promise.resolve());
  }
  await visit(nodes, rootId);
}

async function removeObsoleteChromeNodes (session, pair, operation, desiredNodes, rootId) {
  let desiredIds = new Set();
  function collectDesired (nodes) {
    (Array.isArray(nodes) ? nodes : []).forEach(function (node) {
      if (node.chromeId) {
        desiredIds.add(String(node.chromeId));
      }
      collectDesired(node.children);
    });
  }
  collectDesired(desiredNodes);

  let checkpoint = requireChromeCheckpoint(operation);
  let snapshotIndex = indexChromeSubtree(checkpoint);
  if (!snapshotIndex.nodes.has(String(rootId))) {
    throw new Error("Chrome 同步快照已失效，请重试");
  }
  let eligibleIds = new Set();
  snapshotIndex.nodes.forEach(function (node, id) {
    if (String(id) !== String(rootId) && !desiredIds.has(String(id))) {
      eligibleIds.add(String(id));
    }
  });

  let liveRoot = await getChromeDirectory(rootId);
  if (!liveRoot) {
    throw new Error("Chrome 同步目录已不存在");
  }
  let liveIndex = indexChromeSubtree(liveRoot);
  let candidates = [];
  liveIndex.nodes.forEach(function (node, id) {
    id = String(id);
    if (id === String(rootId) || desiredIds.has(id)) {
      return;
    }
    let snapshotNode = snapshotIndex.nodes.get(id);
    if (!eligibleIds.has(id) || !snapshotNode
        || (typeof snapshotNode.url === "string") !== (typeof node.url === "string")) {
      throw new Error("Chrome 书签在同步过程中出现新内容，已停止删除，请重试");
    }
    let parentId = liveIndex.parents.get(id);
    if (!parentId) {
      throw new Error("Chrome 书签位置异常，已停止删除，请重试");
    }
    parentId = String(parentId);
    if (!eligibleIds.has(parentId) && !desiredIds.has(parentId) && parentId !== String(rootId)) {
      throw new Error("Chrome 书签位置异常，已停止删除，请重试");
    }
    if (String(snapshotIndex.parents.get(id)) !== parentId) {
      throw new Error("Chrome 待删除条目在同步过程中被移动，请重试");
    }
    candidates.push({ id, parentId, folder: typeof node.url !== "string" });
  });

  // 先删除子项。Chrome 的 remove 会拒绝删除非空目录，即使新子项在最后一次读取后才出现。
  for (let candidate of candidates.reverse()) {
    await assertActiveSession(session);
    let currentNode = await getChromeNodeStable(candidate.id);
    if (!currentNode) {
      continue;
    }
    let expectedParentId = snapshotIndex.parents.get(candidate.id);
    if (!expectedParentId || String(currentNode.parentId) !== String(expectedParentId)
        || candidate.folder === (typeof currentNode.url === "string")) {
      throw new Error("Chrome 待删除条目在同步过程中被移动或修改，请重试");
    }
    await assertChromeParentChain(expectedParentId, rootId);

    if (candidate.folder && (await getChromeChildren(candidate.id)).length > 0) {
      throw new Error("待删除目录在同步过程中出现新内容，已停止删除，请重试");
    }
    await assertActiveSession(session);
    await assertChromeNodeAtPosition(candidate.id, expectedParentId, rootId, candidate.folder);
    let intent = { kind: "remove", chromeId: String(candidate.id) };
    await beginChromeWrite(session, pair, operation, intent);
    await removeChromeNode(candidate.id);
    await finishChromeWrite(session, pair, operation, intent);
  }
}

async function orderChromeByDesiredTree (session, pair, operation, desiredNodes, rootId) {
  async function applyOrder (nodes, parentId) {
    let desiredIds = nodes.map(function (node) { return String(node.chromeId); });
    for (let attempt = 0; attempt < 8; attempt++) {
      let children = await getChromeChildren(parentId);
      let currentIds = children.map(function (node) { return String(node.id); });
      if (currentIds.join("\u0000") === desiredIds.join("\u0000")) {
        break;
      }
      for (let i = 0; i < desiredIds.length; i++) {
        let currentIndex = currentIds.indexOf(desiredIds[i]);
        if (currentIndex !== i) {
          let intent = { kind: "move", chromeId: desiredIds[i], parentId: String(parentId), index: i };
          await beginChromeWrite(session, pair, operation, intent);
          await moveChromeNode(desiredIds[i], parentId, i);
          await finishChromeWrite(session, pair, operation, intent);
          currentIds = (await getChromeChildren(parentId)).map(function (node) {
            return String(node.id);
          });
        }
      }
    }
    let finalIds = (await getChromeChildren(parentId)).map(function (node) { return String(node.id); });
    if (finalIds.join("\u0000") !== desiredIds.join("\u0000")) {
      throw new Error("Chrome 书签排序未达到同步结果，请重试");
    }
    for (let node of nodes) {
      if (Array.isArray(node.children) && node.children.length > 0) {
        await applyOrder(node.children, String(node.chromeId));
      }
    }
  }
  await applyOrder(desiredNodes, rootId);
}

function sameChromeTreeWithAppTree (chromeNodes, appNodes) {
  if ((chromeNodes || []).length !== (appNodes || []).length) {
    return false;
  }
  for (let i = 0; i < appNodes.length; i++) {
    let chromeNode = chromeNodes[i];
    let appNode = appNodes[i];
    if (!chromeNode || String(chromeNode.id) !== String(appNode.chromeId)
        || (typeof chromeNode.title === "string" ? chromeNode.title : "") !== appNode.title
        || (typeof chromeNode.url === "string") !== (appNode.url != null)) {
      return false;
    }
    if (typeof appNode.url === "string" && !sameBrowserUrl(chromeNode.url, appNode.url)) {
      return false;
    }
    if (Array.isArray(appNode.children)
        && !sameChromeTreeWithAppTree(chromeNode.children || [], appNode.children)) {
      return false;
    }
  }
  return true;
}

function updateChromeNode (chromeId, node) {
  return new Promise(function (resolve, reject) {
    let changes = { title: typeof node.title === "string" ? node.title : "" };
    if (typeof node.url === "string") {
      changes.url = node.url;
    }
    chrome.bookmarks.update(String(chromeId), changes, function (updated) {
      if (chrome.runtime.lastError || !updated) {
        reject(new Error("更新 Chrome 书签失败"));
        return;
      }
      resolve(updated);
    });
  });
}

async function waitForChromeTree (rootId, nodes) {
  let root = null;
  for (let attempt = 0; attempt < 50; attempt++) {
    root = await getChromeDirectory(rootId);
    if (root) {
      let index = indexChromeSubtree(root);
      let complete = true;
      function visit (items) {
        (Array.isArray(items) ? items : []).forEach(function (node) {
          if (!node.chromeId || !index.nodes.has(String(node.chromeId))) {
            complete = false;
          }
          visit(node.children);
        });
      }
      visit(nodes);
      if (complete) {
        return root;
      }
    }
    await new Promise(function (resolve) {
      setTimeout(resolve, 100);
    });
  }
  return root;
}

function moveChromeNode (chromeId, parentId, index) {
  return new Promise(function (resolve, reject) {
    let details = { parentId: String(parentId) };
    if (Number.isInteger(index)) {
      details.index = index;
    }
    chrome.bookmarks.move(String(chromeId), details, function (moved) {
      if (chrome.runtime.lastError || !moved) {
        reject(new Error("移动 Chrome 书签失败"));
        return;
      }
      resolve(moved);
    });
  });
}

function removeChromeNode (chromeId) {
  return new Promise(function (resolve, reject) {
    chrome.bookmarks.remove(String(chromeId), function () {
      if (chrome.runtime.lastError) {
        reject(new Error("删除 Chrome 书签失败"));
        return;
      }
      resolve();
    });
  });
}

function cloneJson (value) {
  return value == null ? value : JSON.parse(JSON.stringify(value));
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
    let liveChromeRoot = await getChromeDirectory(pending.chromeRootId);
    if (!liveChromeRoot) {
      throw new Error("Chrome 同步目录已不存在");
    }
    let appBaseline = hydrateAppTreeWithItems(response.data.tree, items);
    let pair = Object.assign({}, pending, {
      items,
      appBaseline,
      chromeBaseline: cloneJson(liveChromeRoot.children || []),
      chromeBaselineCompatibility: false,
      tree: appBaseline,
      createdAt: pending.createdAt || Date.now(),
      lastSyncedAt: Date.now(),
      lastSyncError: null,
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
    await setVal(syncStateKey(session.userId, pending), pending);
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

async function createChromeCopyWithIntent (session, pending, parentId, node, operation) {
  let parentChildren = await getChromeChildren(parentId);
  let intent = {
    kind: "create",
    parentId: String(parentId),
    appId: node.appId,
    title: typeof node.title === "string" ? node.title : "",
    url: typeof node.url === "string" ? node.url : null,
    chromeId: null,
    index: parentChildren.length
  };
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
  if (operation) {
    await beginChromeWrite(session, pending, operation, intent);
  } else {
    await setVal(syncStateKey(session.userId, pending), pending);
  }
  await assertChromeParentChain(parentId, pending.chromeRootId);
  await assertActiveSession(session);

  let created = await createChromeBookmark(parentId, node);
  intent.chromeId = String(created.id);
  if (Number.isInteger(created.index)) {
    intent.index = created.index;
  }
  pending.copyAssociations[String(node.appId)] = {
    chromeId: String(created.id),
    chromeParentId: parentId
  };
  pending.updatedAt = Date.now();
  // 即使创建后立即退出或切换账号，也先保存已创建条目的对应关系。
  await setVal(syncStateKey(session.userId, pending), pending);
  await assertChromeNodeAtPosition(String(created.id), parentId, pending.chromeRootId, node.url == null);
  if (operation) {
    await finishChromeWrite(session, pending, operation, intent);
  }
  pending.inFlight = null;
  pending.updatedAt = Date.now();
  await setVal(syncStateKey(session.userId, pending), pending);
  return String(created.id);
}

async function reconcilePendingCopies (session, pending, chromeRoot) {
  let index = indexChromeSubtree(chromeRoot);
  if (pending.inFlight) {
    reconcileInFlightCopy(pending, index);
  }
  pruneCopyAssociations(pending, index);
  pending.updatedAt = Date.now();
  await setVal(syncStateKey(session.userId, pending), pending);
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
    if (!node) {
      delete pending.copyAssociations[appId];
      return;
    }
    let parentId = index.parents.get(String(association.chromeId));
    if (!parentId) {
      delete pending.copyAssociations[appId];
      return;
    }
    if (association.chromeParentId !== String(parentId)) {
      // 同步计划自身的移动不应销毁显式映射；只有条目离开同步范围时才丢弃。
      association.chromeParentId = String(parentId);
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

function indexChromeTree (tree) {
  let nodes = new Map();
  let parents = new Map();
  let root = Array.isArray(tree) ? tree[0] : null;
  if (!root || root.id == null) {
    return { nodes, parents };
  }
  function visit (node) {
    let id = String(node.id);
    nodes.set(id, node);
    (Array.isArray(node.children) ? node.children : []).forEach(function (child) {
      parents.set(String(child.id), id);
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

async function refreshPairScope (session, state, isPair) {
  let snapshot = await getCurrentSnapshot(session.token);
  if (!snapshot) {
    await clearTokenIfCurrent(session.token);
    throw new Error("登录已失效，请重新登录");
  }
  let scopeState = await refreshScopeStates(session.userId, state.profileUuid,
    buildAppDirectories(snapshot.treeData));
  let values = isPair ? scopeState.pairs : scopeState.pendings;
  return values.find(function (item) {
    return item.pairId === state.pairId;
  }) || state;
}

async function assertPairScopeDisjoint (session, pair) {
  let snapshot = await getCurrentSnapshot(session.token);
  if (!snapshot) {
    await clearTokenIfCurrent(session.token);
    throw new Error("登录已失效，请重新登录");
  }
  let scopeState = await refreshScopeStates(session.userId, pair.profileUuid,
    buildAppDirectories(snapshot.treeData));
  let current = scopeState.pairs.find(function (item) {
    return item.pairId === pair.pairId;
  });
  if (current && current.overlapPaused) {
    pair.overlapPaused = true;
    pair.overlapReason = current.overlapReason;
    throw new Error(current.overlapReason || "同步目录范围重叠，请先移开重叠目录");
  }
}

async function refreshScopeStates (userId, profileUuid, appDirectories) {
  let pairs = await getSyncPairs(userId, profileUuid);
  let pendings = await getPendingSyncPairs(userId, profileUuid);
  let chromeTree = await getChromeTree();
  let chromeIndex = indexChromeTree(chromeTree);
  let appById = new Map(appDirectories.map(function (item) {
    return [String(item.id), item];
  }));
  let conflicts = buildScopeConflicts(pairs.concat(pendings), chromeIndex, appById);
  function updateScope (item, storageKey) {
    let chromeNode = chromeIndex.nodes.get(String(item.chromeRootId));
    let appNode = appById.get(String(item.appRootBookmarkId));
    let chromeTitle = chromeNode ? chromeNode.title || "未命名目录" : item.chromeRootTitle;
    let appTitle = appNode ? appNode.name || "未命名目录" : item.appRootTitle;
    let reason = conflicts.get(item.pairId);
    if (item.chromeRootTitle === chromeTitle && item.appRootTitle === appTitle
        && item.overlapReason === reason && Boolean(item.overlapPaused) === Boolean(reason)) {
      return;
    }
    item.chromeRootTitle = chromeTitle;
    item.appRootTitle = appTitle;
    applyScopeStatus(item, reason);
    return setVal(storageKey, item);
  }
  await Promise.all(pairs.map(function (item) {
    return updateScope(item, pairKey(userId, item.pairId));
  }).concat(pendings.map(function (item) {
    return updateScope(item, pendingKey(userId, item.pairId));
  })));
  return { pairs, pendings };
}

function findScopeConflict (pairId, entries, chromeTree, appDirectories) {
  let chromeIndex = indexChromeTree(chromeTree);
  let appById = new Map((Array.isArray(appDirectories) ? appDirectories : []).map(function (item) {
    return [String(item.id), item];
  }));
  return buildScopeConflicts(entries, chromeIndex, appById).get(pairId) || null;
}

function buildScopeConflicts (entries, chromeIndex, appById) {
  let result = new Map();
  for (let i = 0; i < entries.length; i++) {
    for (let j = i + 1; j < entries.length; j++) {
      let first = entries[i];
      let second = entries[j];
      let chromeOverlap = chromeRootsOverlap(first.chromeRootId, second.chromeRootId, chromeIndex);
      let firstApp = appById.get(String(first.appRootBookmarkId));
      let secondApp = appById.get(String(second.appRootBookmarkId));
      let appOverlap = firstApp && secondApp && appPathsOverlap(firstApp.path, secondApp.path);
      if (!chromeOverlap && !appOverlap) {
        continue;
      }
      if (chromeOverlap) {
        let firstName = scopeDisplayName(first, chromeIndex);
        let secondName = scopeDisplayName(second, chromeIndex);
        addScopeConflict(result, first.pairId, second.pairId,
          "Chrome 目录“" + firstName + "”与“" + secondName + "”范围重叠");
      }
      if (appOverlap) {
        addScopeConflict(result, first.pairId, second.pairId,
          "签签世界目录“" + (firstApp.name || "未命名目录") + "”与“"
          + (secondApp.name || "未命名目录") + "”范围重叠");
      }
    }
  }
  let reasons = new Map();
  result.forEach(function (messages, pairId) {
    reasons.set(pairId, "同步目录范围重叠：" + Array.from(messages).join("；"));
  });
  return reasons;
}

function addScopeConflict (result, firstPairId, secondPairId, message) {
  [firstPairId, secondPairId].forEach(function (pairId) {
    if (!result.has(pairId)) {
      result.set(pairId, new Set());
    }
    result.get(pairId).add(message);
  });
}

function scopeDisplayName (item, chromeIndex) {
  let node = chromeIndex.nodes.get(String(item.chromeRootId));
  return node ? node.title || "未命名目录" : item.chromeRootTitle || item.chromeRootId;
}

function applyScopeStatus (item, reason) {
  if (reason) {
    item.overlapPaused = true;
    item.overlapReason = reason;
  } else {
    delete item.overlapPaused;
    delete item.overlapReason;
  }
}

function chromeRootsOverlap (firstId, secondId, index) {
  if (firstId == null || secondId == null) {
    return false;
  }
  let first = String(firstId);
  let second = String(secondId);
  return first === second || chromeIsAncestor(first, second, index) || chromeIsAncestor(second, first, index);
}

function chromeIsAncestor (ancestorId, descendantId, index) {
  let currentId = String(descendantId);
  let visited = new Set();
  while (index.parents.has(currentId)) {
    if (visited.has(currentId)) {
      return false;
    }
    visited.add(currentId);
    currentId = String(index.parents.get(currentId));
    if (currentId === String(ancestorId)) {
      return true;
    }
  }
  return false;
}

function appPathsOverlap (firstPath, secondPath) {
  if (typeof firstPath !== "string" || typeof secondPath !== "string") {
    return false;
  }
  return firstPath === secondPath || firstPath.startsWith(secondPath + ".")
    || secondPath.startsWith(firstPath + ".");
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
        depth,
        path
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

function syncStateKey (userId, value) {
  if (Array.isArray(value.appBaseline) || Object.prototype.hasOwnProperty.call(value, "operation")) {
    return pairKey(userId, value.pairId);
  }
  return pendingKey(userId, value.pairId);
}

function pairKey (userId, pairId) {
  return SYNC_PAIR_PREFIX + userId + ":" + pairId;
}

function pendingKey (userId, pairId) {
  return SYNC_PENDING_PREFIX + userId + ":" + pairId;
}

async function getSyncPairs (userId, profileUuid) {
  return valuesForProfile(await getAllLocalStorage(), SYNC_PAIR_PREFIX + userId + ":", profileUuid);
}

async function getPendingSyncPairs (userId, profileUuid) {
  return valuesForProfile(await getAllLocalStorage(), SYNC_PENDING_PREFIX + userId + ":", profileUuid);
}

async function getSyncPair (userId, pairId) {
  if (!UUID_PATTERN.test(String(pairId || ""))) {
    return null;
  }
  let pair = await getVal(pairKey(userId, pairId));
  return pair && typeof pair === "object" ? pair : null;
}

async function getPendingSyncPair (userId, pairId) {
  if (!UUID_PATTERN.test(String(pairId || ""))) {
    return null;
  }
  let pending = await getVal(pendingKey(userId, pairId));
  return pending && typeof pending === "object" ? pending : null;
}

function valuesForProfile (all, prefix, profileUuid) {
  let values = Object.keys(all).filter(function (key) {
    return key.startsWith(prefix);
  }).map(function (key) {
    return all[key];
  }).filter(function (value) {
    return value && typeof value === "object" && value.profileUuid === profileUuid;
  });
  values.sort(function (left, right) {
    return (left.createdAt || 0) - (right.createdAt || 0);
  });
  return values;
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
    itemCount: pair.items && typeof pair.items === "object" ? Object.keys(pair.items).length : 0,
    lastSyncedAt: pair.lastSyncedAt || pair.updatedAt || null,
    lastSyncError: pair.lastSyncError || null,
    canRetry: Boolean(pair.operation),
    overlapPaused: Boolean(pair.overlapPaused),
    overlapReason: pair.overlapReason || null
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
    updatedAt: pending.updatedAt,
    overlapPaused: Boolean(pending.overlapPaused),
    overlapReason: pending.overlapReason || null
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

function getChromeTree () {
  return new Promise(function (resolve, reject) {
    chrome.bookmarks.getTree(function (tree) {
      if (chrome.runtime.lastError || !Array.isArray(tree) || tree.length === 0) {
        reject(new Error("读取 Chrome 书签树失败"));
        return;
      }
      resolve(tree);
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

async function getChromeNodeStable (id) {
  for (let attempt = 0; attempt < 50; attempt++) {
    let node = await getChromeNode(id);
    if (node) {
      return node;
    }
    await new Promise(function (resolve) {
      setTimeout(resolve, 100);
    });
  }
  return null;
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
  let root = await getChromeNodeStable(rootId);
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
    let current = await getChromeNodeStable(currentId);
    if (!current || typeof current.url === "string" || !current.parentId) {
      throw new Error("Chrome 目录已移动或不存在，请重试");
    }
    currentId = String(current.parentId);
  }
}

async function assertChromeNodeAtPosition (chromeId, expectedParentId, rootId, expectFolder) {
  let node = await getChromeNodeStable(chromeId);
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
