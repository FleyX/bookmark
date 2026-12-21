importScripts("static/js/config.js", "static/js/sync-scheduler.js");

var ADD_BOOKMARK_MENU_ID = "addBookmark";
var BOOKMARK_DRAFT_PREFIX = "bookmarkDraft:";
var SYNC_PROFILE_KEY = "syncProfileUuid";
var SYNC_SESSION_KEY = "syncSessionUuid";
var SESSION_EXPIRY_ALARM = "bookmarkSessionExpiry";
var SYNC_PAIR_PREFIX = "syncPair:";
var SYNC_PENDING_PREFIX = "syncPending:";
var UUID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;
var REQUEST_TIMEOUT_MS = 15000;
var APP_MAX_TITLE_CODE_POINTS = 2000;
var APP_MAX_URL_BYTES = 65535;
var syncTaskTail = Promise.resolve();
var tokenMutationTail = Promise.resolve();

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

chrome.commands.onCommand.addListener(function (command, tab) {
  if (command !== "open-bookmark-side-panel" || !tab || !Number.isInteger(tab.windowId)
      || !chrome.sidePanel || typeof chrome.sidePanel.open !== "function") {
    return;
  }
  chrome.sidePanel.open({ windowId: tab.windowId }).then(function () {
    chrome.runtime.sendMessage({
      code: "focusSidePanelSearch",
      data: { windowId: tab.windowId },
      receiver: "sidePanel"
    }, function () {
      // 侧栏尚未加载或没有监听者时，不影响打开操作。
      void chrome.runtime.lastError;
    });
  }).catch(function () {});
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

function isPermanentChromeItemError (message) {
  return /invalid url|invalid bookmark|invalid value|too long|not allowed/i.test(String(message || ""));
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
    || data.code === "retrySyncPair" || data.code === "syncNow"
    || data.code === "previewFirstSync" || data.code === "confirmFirstSync"
    || data.code === "pauseSyncPair" || data.code === "resumeSyncPair"
    || data.code === "unpairSyncPair" || data.code === "cancelSyncReplacement"
    || data.code === "resumeSyncReplacement" || data.code === "getSyncSession";
  if (data.code == 'setToken') {
    trusted = isTrustedLoginContentSender(sender);
  } else if (data.code == 'getToken' || data.code == "clearToken") {
    trusted = isTrustedPopupSender(sender);
  } else if (data.code === "bookmarkSessionExpired") {
    trusted = sender.id === chrome.runtime.id && sender.frameId === 0 && typeof sender.url === "string"
      && sender.url.startsWith(chrome.runtime.getURL("bookmark/index.html") + "#draft=");
  } else if (data.code == "getSidePanelBookmarks") {
    trusted = isTrustedSidePanelSender(sender);
  } else if (syncMessage) {
    trusted = isTrustedOptionsSender(sender);
  }
  if (!trusted) {
    return;
  }

  let handler = syncMessage
    ? handleSyncMessage(data.code, data.data, data.sessionId)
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
    return runSerializedTokenMutation(async function () {
      let all = await getAllLocalStorage();
      let updates = { token: data };
      if (all.token !== data || !isSyncSessionId(all[SYNC_SESSION_KEY])) {
        updates[SYNC_SESSION_KEY] = crypto.randomUUID();
      }
      await setVals(updates);
      notifyBookmarkLoginCompleted(sender);
      let session = await getSessionAccount();
      ensureSyncAlarm(session).then(function (enabled) {
        if (enabled) {
          scheduleAutomaticSync(0, "session-resume", session);
        }
      }).catch(function () {});
      return { ok: true, authenticated: true };
    });
  } else if (code == 'getToken') {
    let token = await getVal("token");
    return { ok: true, authenticated: Boolean(token) };
  } else if (code == "clearToken") {
    let token = await runSerializedTokenMutation(async function () {
      let current = await getVal("token");
      await clearSession();
      return current;
    });
    let revoked = true;
    if (token) {
      try {
        let result = await requestJson(bookmarkHost + "/bookmark/api/user/logout", {
          method: "POST", headers: { "jwt-token": token }
        });
        revoked = result.code === 1 || result.code === -1;
      } catch (err) {
        revoked = false;
      }
    }
    return { ok: true, authenticated: false, revoked };
  } else if (code === "bookmarkSessionExpired") {
    let session = await getSessionAccount();
    if (session && session.sessionId === data) {
      await clearTokenIfCurrent(session);
    }
    return { ok: true };
  } else if (code == "getSidePanelBookmarks") {
    let session = await getSessionAccount();
    if (!session) {
      return { ok: true, authenticated: false };
    }
    let snapshot = await getCurrentSnapshot(session.token);
    if (!snapshot) {
      await clearTokenIfCurrent(session);
      return { ok: true, authenticated: false };
    }
    if (session.token !== await getVal("token")) {
      return { ok: true, authenticated: false };
    }
    return { ok: true, authenticated: true, treeData: snapshot.treeData };
  }
  return { ok: false };
}

function handleSyncMessage (code, data, requestedSessionId) {
  if (code === "getSyncState") {
    return runSerializedSyncTask(getSyncState);
  }
  if (code === "getSyncSession") {
    return getSyncSessionState();
  }
  // 捕获消息进入时的会话，队列等待期间发生退出或切换时绝不改在另一个账号上执行。
  let entrySessionPromise = getSessionAccount();
  return runSerializedSyncTask(async function () {
    let entrySession = await entrySessionPromise;
    await assertSessionUnchanged(entrySession);
    if (!entrySession) {
      throw new Error("请先登录签签世界");
    }
    if (requestedSessionId !== entrySession.sessionId) {
      throw new Error("登录账号已变化，请刷新后重试");
    }
    if (code === "startSyncPair") {
      return startSyncPair(data, entrySession);
    }
    if (code === "previewFirstSync") {
      return previewFirstSync(data, entrySession);
    }
    if (code === "confirmFirstSync") {
      return confirmFirstSync(data, entrySession);
    }
    if (code === "retrySyncPair") {
      return retrySyncPair(data, entrySession);
    }
    if (code === "syncNow") {
      return syncNow(data, entrySession);
    }
    if (code === "pauseSyncPair") {
      return pauseSyncPair(data, entrySession);
    }
    if (code === "resumeSyncPair") {
      return resumeSyncPair(data, entrySession);
    }
    if (code === "unpairSyncPair") {
      return unpairSyncPair(data, entrySession);
    }
    if (code === "cancelSyncReplacement") {
      return cancelSyncReplacement(data, entrySession);
    }
    if (code === "resumeSyncReplacement") {
      return resumeSyncReplacement(data, entrySession);
    }
    throw new Error("不支持的同步操作");
  });
}

async function getSyncSessionState () {
  let session = await getSessionAccount();
  return {
    ok: true,
    authenticated: Boolean(session),
    sessionId: session ? session.sessionId : await getOrCreateSyncSessionId()
  };
}

function isSyncSessionId (value) {
  return typeof value === "string" && UUID_PATTERN.test(value);
}

async function getOrCreateSyncSessionId () {
  let sessionId = await getVal(SYNC_SESSION_KEY);
  if (isSyncSessionId(sessionId)) {
    return sessionId;
  }
  return runSerializedTokenMutation(async function () {
    let current = await getVal(SYNC_SESSION_KEY);
    if (isSyncSessionId(current)) {
      return current;
    }
    let fresh = crypto.randomUUID();
    await setVal(SYNC_SESSION_KEY, fresh);
    return fresh;
  });
}

async function assertSessionUnchanged (expected) {
  let current = await getSessionAccount();
  if (!expected && !current) {
    return null;
  }
  if (!expected || !current || current.userId !== expected.userId || current.token !== expected.token
      || current.sessionId !== expected.sessionId) {
    throw new Error("登录账号已变化，已停止当前操作，请刷新后重试");
  }
  return current;
}

function runSerializedSyncTask (task) {
  let result = syncTaskTail.then(task, task);
  syncTaskTail = result.catch(function () {
    // 串行队列吞掉单个任务失败，下一次尝试仍可继续。
  });
  return result;
}

function runSerializedTokenMutation (task) {
  let result = tokenMutationTail.then(task, task);
  tokenMutationTail = result.catch(function () {
    // 单个会话写失败不能阻塞后续登录或退出。
  });
  return result;
}

async function persistActiveSync (session, pair) {
  if (pair && pair.firstSyncPending) {
    await setVal(pendingKey(session.userId, pair.pairId), pair);
    return;
  }
  await setVal(pairKey(session.userId, pair.pairId), pair);
}

async function persistSyncState (session, value) {
  if (value && value.firstSyncPending) {
    await setVal(pendingKey(session.userId, value.pairId), value);
    return;
  }
  await setVal(syncStateKey(session.userId, value), value);
}

async function getSyncState () {
  let session = await getSessionAccount();
  let sessionId = session ? session.sessionId : await getOrCreateSyncSessionId();
  if (!session) {
    return {
      ok: true,
      authenticated: false,
      sessionId: sessionId,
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
    if (!await clearTokenIfCurrent(session)) {
      return getSyncState();
    }
    return {
      ok: true,
      authenticated: false,
      sessionId: await getOrCreateSyncSessionId(),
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
    await ensureSyncAlarm(session);
  }
  await assertActiveSession(session);
  let pairs = scopeState.pairs.map(sanitizePair);
  let pendings = scopeState.pendings.map(sanitizePending);
  return {
    ok: true,
    authenticated: true,
    sessionId: sessionId,
    bookmarksPermission,
    appDirectories,
    pairs,
    pendings,
    pair: pairs[0] || null,
    pending: pendings[0] || null
  };
}

async function pauseSyncPair (data, boundSession) {
  let session = await requireBoundSyncSession(boundSession);
  let profileUuid = await getOrCreateProfileUuid();
  let pairId = data && typeof data.pairId === "string" ? data.pairId : "";
  let pair = await getSyncPair(session.userId, pairId);
  if (!pair || pair.profileUuid !== profileUuid) {
    throw new Error("尚未建立可暂停的目录对");
  }
  if (pair.unpairing || pair.unpairPending) {
    throw new Error("正在解除该目录对，请稍后刷新状态");
  }
  pair.manualPaused = true;
  pair.manualPausedAt = Date.now();
  pair.pauseReason = "用户已暂停同步";
  pair.unpairPending = false;
  pair.unpairError = null;
  pair.updatedAt = Date.now();
  await persistPairStatus(session, pair);
  await ensureSyncAlarm(session);
  return { ok: true, pair: sanitizePair(pair) };
}

async function resumeSyncPair (data, boundSession) {
  let session = await requireBoundSyncSession(boundSession);
  let profileUuid = await getOrCreateProfileUuid();
  let pairId = data && typeof data.pairId === "string" ? data.pairId : "";
  let pair = await getSyncPair(session.userId, pairId);
  if (!pair || pair.profileUuid !== profileUuid) {
    throw new Error("尚未建立可恢复的目录对");
  }
  if (pair.unpairing || pair.unpairPending) {
    throw new Error("正在解除该目录对，不能恢复同步");
  }
  if (pair.replacementAttempt || pair.replacementUnpaired) {
    throw new Error("目录替换已开始，请继续完成");
  }
  pair = await refreshPairScope(session, pair, true);
  if (pair.missingRootPaused) {
    throw new Error(pair.missingRootReason || "同步目录已缺失，请重新选择目录");
  }
  if (pair.overlapPaused && !pair.overlapResolved) {
    throw new Error(pair.overlapReason || "同步目录范围仍然重叠，请先处理重叠目录");
  }
  pair.manualPaused = false;
  pair.manualPausedAt = null;
  pair.pauseReason = null;
  if (pair.overlapPaused && pair.overlapResolved) {
    clearOverlapPause(pair);
  }
  pair.updatedAt = Date.now();
  await persistPairStatus(session, pair);
  await ensureSyncAlarm(session);
  return syncOnePair(session, pair, true);
}

async function unpairSyncPair (data, boundSession) {
  let session = await requireBoundSession(boundSession);
  let profileUuid = await getOrCreateProfileUuid();
  let pairId = data && typeof data.pairId === "string" ? data.pairId : "";
  let active = await getSyncPair(session.userId, pairId);
  let pending = await getPendingSyncPair(session.userId, pairId);
  let record = active || pending;
  if (!record || record.profileUuid !== profileUuid) {
    throw new Error("没有可解除的同步目录对");
  }

  // 命令一开始就持久化暂停状态，后续网络中断或 worker 退出都不会继续同步。
  let started = Date.now();
  [active, pending].forEach(function (item) {
    if (!item) {
      return;
    }
    item.unpairing = true;
    item.unpairPending = true;
    item.manualPaused = true;
    item.pauseReason = "正在解除同步目录对";
    item.unpairError = null;
    item.updatedAt = started;
  });
  if (active) {
    await setVal(pairKey(session.userId, active.pairId), active);
  }
  if (pending) {
    await setVal(pendingKey(session.userId, pending.pairId), pending);
  }
  notifySyncStateChanged(pairId);

  try {
    await requestServerUnpair(session, record);
    await clearVal(pairKey(session.userId, pairId));
    await clearVal(pendingKey(session.userId, pairId));
    notifySyncStateChanged(pairId);
    await ensureSyncAlarm(session);
    return { ok: true, removed: true, pairId: pairId };
  } catch (err) {
    let message = safeErrorText(err);
    let markUnpairFailure = function (item) {
      item.unpairing = false;
      item.unpairPending = true;
      item.manualPaused = true;
      item.pauseReason = "解除未确认，请重试";
      item.unpairError = message;
      item.updatedAt = Date.now();
    };
    if (active) {
      markUnpairFailure(active);
      await setVal(pairKey(session.userId, active.pairId), active);
    }
    if (pending) {
      markUnpairFailure(pending);
      await setVal(pendingKey(session.userId, pending.pairId), pending);
    }
    notifySyncStateChanged(pairId);
    await ensureSyncAlarm(session);
    throw err;
  }
}

async function cancelSyncReplacement (data, boundSession) {
  let session = await requireBoundSession(boundSession);
  let profileUuid = await getOrCreateProfileUuid();
  let pairId = data && typeof data.pairId === "string" ? data.pairId : "";
  let pair = await getSyncPair(session.userId, pairId);
  if (!pair || pair.profileUuid !== profileUuid) {
    throw new Error("待恢复的目录对不存在");
  }
  if (pair.replacementAttempt || pair.replacementUnpaired) {
    throw new Error("替换流程已开始，请继续完成或解除原目录对");
  }
  delete pair.replacementDraft;
  delete pair.replacementError;
  pair.updatedAt = Date.now();
  await persistPairStatus(session, pair);
  return { ok: true, pair: sanitizePair(pair) };
}

async function requestServerUnpair (session, record) {
  await assertActiveSession(session);
  let result = await requestJson(bookmarkHost + "/bookmark/api/bookmark/sync/unpair", {
    method: "DELETE",
    headers: {
      "Content-Type": "application/json",
      "jwt-token": session.token
    },
    body: JSON.stringify({
      pairId: record.pairId,
      profileUuid: record.profileUuid,
      chromeRootId: record.chromeRootId,
      appRootBookmarkId: record.appRootBookmarkId
    })
  });
  if (result.code === -1) {
    await clearTokenIfCurrent(session);
    throw new Error("登录已失效，请重新登录");
  }
  if (result.code !== 1) {
    throw new Error(result.message || "解除同步目录对失败，请重试");
  }
}

function clearOverlapPause (pair) {
  pair.overlapPaused = false;
  pair.overlapReason = null;
  pair.overlapResolved = false;
  if (pair.syncStatus === "overlap") {
    pair.syncStatus = pair.statusBeforeOverlap
      || ((pair.failedItems && pair.failedItems.length > 0) ? "partial"
        : pair.lastSyncError ? "retryable" : "ready");
  }
  delete pair.statusBeforeOverlap;
}

async function startSyncPair (data, boundSession) {
  let session = await requireBoundSyncSession(boundSession);
  let mode = data && typeof data.mode === "string" ? data.mode : "MERGE";
  if (mode !== "MERGE") {
    return previewFirstSync(data, session);
  }
  let replacementPairId = normalizeReplacementPairId(data && data.replacePairId);
  let selection = await resolveFirstSyncSelection(session, data);
  let profileUuid = await getOrCreateProfileUuid();
  let pairId = typeof data.pairId === "string" && UUID_PATTERN.test(data.pairId)
    ? data.pairId : crypto.randomUUID();
  let pending = {
    pairId,
    profileUuid,
    chromeRootId: selection.chromeDirectory.id,
    chromeRootTitle: selection.chromeDirectory.title || "未命名目录",
    appRootBookmarkId: selection.appDirectory.id,
    appRootTitle: selection.appDirectory.name || "未命名目录",
    replacementPairId: replacementPairId,
    createdAt: Date.now(),
    updatedAt: Date.now(),
    lastError: null,
    copyAssociations: {},
    inFlight: null
  };
  await assertFirstSyncScope(session, selection, pairId, replacementPairId, [pending]);
  if (replacementPairId) {
    let oldPair = await requireReplacementPair(session, profileUuid, replacementPairId);
    await storeReplacementDraft(session, oldPair, {
      replacePairId: replacementPairId,
      pairId: pairId,
      mode: "MERGE",
      chromeRootId: pending.chromeRootId,
      chromeRootTitle: pending.chromeRootTitle,
      appRootBookmarkId: pending.appRootBookmarkId,
      appRootTitle: pending.appRootTitle,
      operationId: crypto.randomUUID(),
      updatedAt: Date.now()
    });
    await performReplacementHandoff(session, replacementPairId);
    await assertFirstSyncScope(session, selection, pairId, replacementPairId, [pending]);
  }
  await setVal(pendingKey(session.userId, pairId), pending);
  return mergePair(session, pending);
}

async function previewFirstSync (data, boundSession) {
  let session = await requireBoundSyncSession(boundSession);
  let mode = data && data.mode;
  if (mode !== "KEEP_APP" && mode !== "KEEP_BROWSER") {
    throw new Error("请选择保留应用侧或保留浏览器侧");
  }
  let selection = await resolveFirstSyncSelection(session, data);
  let pairId = typeof data.pairId === "string" && UUID_PATTERN.test(data.pairId) ? data.pairId : crypto.randomUUID();
  let operationId = typeof data.operationId === "string" && UUID_PATTERN.test(data.operationId)
    ? data.operationId : crypto.randomUUID();
  let replacementPairId = normalizeReplacementPairId(data && data.replacePairId);
  await assertFirstSyncScope(session, selection, pairId, replacementPairId);
  let payload = await requestOverwritePreview(session, selection, pairId, mode, replacementPairId);
  let preview = buildFirstSyncPreview(payload, selection, mode, pairId, operationId, replacementPairId);
  if (replacementPairId) {
    let oldPair = await requireReplacementPair(session, selection.profileUuid, replacementPairId);
    await storeReplacementDraft(session, oldPair, cloneJson(preview));
  }
  return { ok: true, preview: preview };
}

async function confirmFirstSync (data, boundSession) {
  let session = await requireBoundSyncSession(boundSession);
  let requested = data && data.preview;
  if (requested && !requested.mode) {
    requested.mode = requested.direction;
  }
  if (!requested || (requested.mode !== "KEEP_APP" && requested.mode !== "KEEP_BROWSER")) {
    throw new Error("覆盖预览已失效，请重新预览");
  }
  if (!UUID_PATTERN.test(String(requested.pairId || ""))
      || !UUID_PATTERN.test(String(requested.operationId || ""))
      || !/^[0-9a-f]{64}$/.test(String(requested.fingerprint || ""))) {
    throw new Error("覆盖预览已失效，请重新预览");
  }
  let selection = await resolveFirstSyncSelection(session, requested);
  await assertFirstSyncPreviewOwner(session, selection, requested);
  let replacementPairId = normalizeReplacementPairId(requested.replacementPairId || requested.replacePairId);
  await assertFirstSyncScope(session, selection, requested.pairId, replacementPairId);
  if (replacementPairId) {
    let oldPair = await requireReplacementPair(session, selection.profileUuid, replacementPairId);
    await storeReplacementDraft(session, oldPair, cloneJson(requested));
  }
  let pending = await persistFirstSyncConfirmation(session, selection, requested);
  if (replacementPairId) {
    let oldPair = await requireReplacementPair(session, selection.profileUuid, replacementPairId);
    oldPair.replacementAttempt = { newPairId: requested.pairId, mode: requested.mode };
    await persistPairStatus(session, oldPair);
  }
  let approvedChrome = firstSyncChromeRoot(requested);
  let liveChrome = await getChromeDirectory(approvedChrome.id);
  if (!liveChrome) {
    throw new Error("所选 Chrome 目录已不存在");
  }
  // 本地变更后只查原操作回执，不能用旧快照发起新的覆盖。
  let receiptOnly = liveChrome.title !== approvedChrome.title
    || String(liveChrome.parentId || "") !== approvedChrome.parentId
    || !sameChromeSubtrees(liveChrome.children || [], approvedChrome.children);
  let body = {
    pairId: requested.pairId,
    profileUuid: selection.profileUuid,
    chromeRootId: requested.chromeRootId,
    chromeRootTitle: requested.chromeRootTitle,
    chromeRootParentId: requested.chromeRootParentId,
    appRootBookmarkId: requested.appRootBookmarkId,
    direction: requested.mode,
    fingerprint: requested.fingerprint,
    operationId: requested.operationId,
    replacementPairId: replacementPairId,
    receiptOnly,
    chromeTree: cloneJson(requested.chromeTree || [])
  };
  await assertActiveSession(session);
  let response = await requestJson(bookmarkHost + "/bookmark/api/bookmark/sync/overwrite/confirm", {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "jwt-token": session.token
    },
    body: JSON.stringify(body)
  });
  if (response.code === -1) {
    await clearTokenIfCurrent(session);
    throw new Error("登录已失效，请重新登录");
  }
  if (response.code !== 1 || !response.data) {
    throw new Error(response.message || "首次同步覆盖失败，请重试");
  }
  if (response.data.stale) {
    await clearFirstSyncConfirmationAttempt(session, requested);
    let payload = response.data.preview;
    if (!payload) {
      selection = await resolveFirstSyncSelection(session, requested);
      await assertFirstSyncScope(session, selection, requested.pairId, replacementPairId);
      payload = await requestOverwritePreview(session, selection, requested.pairId, requested.mode,
        replacementPairId);
    }
    let fresh = buildFirstSyncPreview(payload, selection, requested.mode, requested.pairId,
      crypto.randomUUID(), replacementPairId);
    if (replacementPairId) {
      let oldPair = await getSyncPair(session.userId, replacementPairId);
      if (oldPair) {
        oldPair.replacementAttempt = null;
        await storeReplacementDraft(session, oldPair, cloneJson(fresh));
      }
    }
    return { ok: true, stale: true, preview: fresh };
  }
  let accepted = response.data;
  if (accepted.pairId !== requested.pairId || accepted.operationId !== requested.operationId
      || typeof accepted.revision !== "string" || !Array.isArray(accepted.tree)) {
    throw new Error("服务端返回的首次同步结果无效，请重试");
  }
  if (replacementPairId) {
    let oldPair = await requireReplacementPair(session, selection.profileUuid, replacementPairId);
    oldPair.replacementAttempt = null;
    oldPair.replacementUnpaired = true;
    oldPair.manualPaused = true;
    oldPair.pauseReason = "等待完成目录替换";
    await persistPairStatus(session, oldPair);
  }
  if (requested.mode === "KEEP_BROWSER") {
    return completeBrowserOverwrite(session, pending, requested, accepted);
  }
  return prepareApplicationOverwrite(session, pending, requested, accepted);
}

async function requireSyncSession () {
  let session = await getSessionAccount();
  if (!session) {
    throw new Error("请先登录签签世界");
  }
  if (!await hasBookmarksPermission()) {
    throw new Error("请先授权访问 Chrome 书签");
  }
  return session;
}

async function requireBoundSession (boundSession) {
  if (!boundSession) {
    let session = await getSessionAccount();
    if (!session) {
      throw new Error("请先登录签签世界");
    }
    return session;
  }
  await assertSessionUnchanged(boundSession);
  return boundSession;
}

async function requireBoundSyncSession (boundSession) {
  if (!boundSession) {
    return requireSyncSession();
  }
  await assertSessionUnchanged(boundSession);
  if (!await hasBookmarksPermission()) {
    throw new Error("请先授权访问 Chrome 书签");
  }
  return boundSession;
}

async function resolveFirstSyncSelection (session, data) {
  if (!data || !Number.isInteger(data.appRootBookmarkId) || typeof data.chromeRootId !== "string"
      || data.chromeRootId.trim() === "") {
    throw new Error("请选择完整的同步目录");
  }
  let snapshot = await getCurrentSnapshot(session.token);
  if (!snapshot) {
    await clearTokenIfCurrent(session);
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
  return {
    snapshot,
    appDirectory,
    chromeDirectory,
    profileUuid,
    ownerScope: await getAccountScopeId(session, profileUuid),
    appDirectories: buildAppDirectories(snapshot.treeData)
  };
}

async function assertFirstSyncPreviewOwner (session, selection, requested) {
  if (requested.profileUuid && requested.profileUuid !== selection.profileUuid) {
    throw new Error("覆盖预览不属于当前 Chrome 配置，请重新预览");
  }
  if (requested.ownerScope) {
    if (requested.ownerScope !== selection.ownerScope) {
      throw new Error("覆盖预览属于其他登录账号，请重新预览");
    }
    return;
  }
  // 兼容升级前已落盘的确认请求；只接受当前账号下同一操作的本机回执。
  let pending = await getPendingSyncPair(session.userId, requested.pairId);
  if (!pending || pending.profileUuid !== selection.profileUuid
      || !pending.confirmationAttempt
      || pending.confirmationAttempt.operationId !== requested.operationId) {
    throw new Error("覆盖预览不属于当前登录账号，请重新预览");
  }
}

async function assertFirstSyncScope (session, selection, pairId, replacementPairId, extraEntries) {
  let pairs = await getSyncPairs(session.userId, selection.profileUuid);
  let pendings = await getPendingSyncPairs(session.userId, selection.profileUuid);
  let candidate = {
    pairId,
    profileUuid: selection.profileUuid,
    chromeRootId: selection.chromeDirectory.id,
    appRootBookmarkId: selection.appDirectory.id
  };
  let existing = pairs.concat(pendings).filter(function (item) {
    return item.pairId !== pairId && item.pairId !== replacementPairId;
  }).concat(Array.isArray(extraEntries) ? extraEntries : []);
  if (!existing.some(function (item) { return item.pairId === pairId; })) {
    existing.push(candidate);
  }
  let chromeTree = await getChromeTree();
  await assertChromeRootNotReservedByOtherAccount(session, selection.profileUuid,
    selection.chromeDirectory.id, chromeTree);
  let conflict = findScopeConflict(pairId, existing, chromeTree, selection.appDirectories);
  if (conflict) {
    throw new Error(conflict);
  }
}

async function assertChromeRootNotReservedByOtherAccount (session, profileUuid, chromeRootId, chromeTree) {
  let all = await getAllLocalStorage();
  let reservations = reservationRecordsForOtherAccounts(all, session.userId, profileUuid);
  if (reservations.length === 0) {
    return;
  }
  let index = indexChromeTree(chromeTree || await getChromeTree());
  let blocked = reservations.some(function (record) {
    return chromeRootsOverlap(chromeRootId, record.chromeRootId, index);
  });
  if (blocked) {
    throw new Error("该 Chrome 目录已被本配置中的其他账号配对或等待解除。请先切回原账号解除旧配对，再为当前账号选择首次同步方式。");
  }
}

function reservationRecordsForOtherAccounts (all, currentUserId, profileUuid) {
  let records = [];
  Object.keys(all).forEach(function (key) {
    let prefix = key.startsWith(SYNC_PAIR_PREFIX) ? SYNC_PAIR_PREFIX
      : key.startsWith(SYNC_PENDING_PREFIX) ? SYNC_PENDING_PREFIX : null;
    if (!prefix) {
      return;
    }
    let accountAndPair = key.slice(prefix.length);
    let separator = accountAndPair.indexOf(":");
    if (separator <= 0) {
      return;
    }
    let userId = accountAndPair.slice(0, separator);
    let record = all[key];
    if (userId === currentUserId || !record || typeof record !== "object"
        || record.profileUuid !== profileUuid || record.chromeRootId == null) {
      return;
    }
    // 已配对、首次同步未完成、解除未确认以及在替换交接中的记录都保持预留。
    records.push(record);
  });
  return records;
}

async function requestOverwritePreview (session, selection, pairId, mode, replacementPairId) {
  let response = await requestJson(bookmarkHost + "/bookmark/api/bookmark/sync/overwrite/preview", {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "jwt-token": session.token
    },
    body: JSON.stringify({
      pairId,
      profileUuid: selection.profileUuid,
      chromeRootId: selection.chromeDirectory.id,
      chromeRootTitle: typeof selection.chromeDirectory.title === "string" ? selection.chromeDirectory.title : "",
      chromeRootParentId: String(selection.chromeDirectory.parentId || ""),
      appRootBookmarkId: selection.appDirectory.id,
      replacementPairId: replacementPairId || null,
      direction: mode,
      chromeTree: toChromeSyncTree(selection.chromeDirectory.children || [])
    })
  });
  if (response.code === -1) {
    await clearTokenIfCurrent(session);
    throw new Error("登录已失效，请重新登录");
  }
  if (response.code !== 1 || !response.data) {
    throw new Error(response.message || "覆盖预览失败，请重试");
  }
  return response.data;
}

function buildFirstSyncPreview (payload, selection, mode, pairId, operationId, replacementPairId) {
  if (!payload || !/^[0-9a-f]{64}$/.test(String(payload.fingerprint || ""))
      || !Array.isArray(payload.tree) || !Number.isInteger(payload.deletedCount)
      || payload.deletedCount < 0) {
    throw new Error("覆盖预览结果无效，请重试");
  }
  return {
    pairId,
    replacementPairId: replacementPairId || null,
    operationId,
    mode,
    direction: payload.direction || mode,
    fingerprint: payload.fingerprint,
    appRevision: payload.appRevision,
    deletedCount: payload.deletedCount,
    affectedProfiles: Array.isArray(payload.affectedProfiles) ? payload.affectedProfiles : [],
    tree: payload.tree,
    chromeTree: toChromeSyncTree(selection.chromeDirectory.children || []),
    chromeRootId: selection.chromeDirectory.id,
    chromeRootTitle: typeof selection.chromeDirectory.title === "string"
      ? selection.chromeDirectory.title : "未命名目录",
    chromeRootParentId: String(selection.chromeDirectory.parentId || ""),
    appRootBookmarkId: selection.appDirectory.id,
    appRootTitle: selection.appDirectory.name || "未命名目录",
    profileUuid: selection.profileUuid,
    ownerScope: selection.ownerScope
  };
}

async function persistFirstSyncConfirmation (session, selection, preview) {
  let pending = await getPendingSyncPair(session.userId, preview.pairId);
  if (!pending) {
    pending = Object.assign(firstSyncPairBase(selection, preview), {
      firstSyncPending: true,
      items: {},
      appBaseline: [],
      chromeBaseline: cloneJson(preview.chromeTree || []),
      chromeBaselineCompatibility: false,
      tree: [],
      operation: null,
      syncStatus: "running",
      lastSyncError: null,
      failedItems: [],
      failedAppIds: [],
      failedChromeIds: [],
      protectedChromeIds: [],
      retryCount: 0,
      nextRetryAt: null,
      autoRetry: false
    });
  } else {
    pending = normalizePairSyncData(pending);
  }
  pending.firstSyncPending = true;
  pending.firstSyncMode = preview.mode;
  pending.confirmationAttempt = {
    operationId: preview.operationId,
    preview: cloneJson(preview)
  };
  pending.confirmationPreview = cloneJson(preview);
  pending.confirmationChromeSnapshot = firstSyncChromeRoot(preview);
  pending.lastError = null;
  pending.lastSyncError = null;
  pending.syncStatus = "running";
  pending.lastSyncAttemptAt = Date.now();
  pending.updatedAt = Date.now();
  await setVal(pendingKey(session.userId, pending.pairId), pending);
  return pending;
}

async function clearFirstSyncConfirmationAttempt (session, preview) {
  let pending = await getPendingSyncPair(session.userId, preview.pairId);
  if (!pending || !pending.confirmationAttempt
      || pending.confirmationAttempt.operationId !== preview.operationId) {
    return;
  }
  delete pending.confirmationAttempt;
  pending.updatedAt = Date.now();
  if (!pending.confirmationOperationId && !pending.operation) {
    await clearVal(pendingKey(session.userId, pending.pairId));
    return;
  }
  pending.syncStatus = pending.firstSyncMode === "KEEP_APP" && pending.needsFreshPreview
    ? "retryable" : (pending.syncStatus === "running" ? "retryable" : pending.syncStatus);
  await setVal(pendingKey(session.userId, pending.pairId), pending);
}

function firstSyncChromeRoot (preview) {
  return {
    id: String(preview.chromeRootId),
    title: typeof preview.chromeRootTitle === "string" ? preview.chromeRootTitle : "",
    parentId: String(preview.chromeRootParentId || ""),
    children: cloneJson(preview.chromeTree || [])
  };
}

function firstSyncPairBase (selection, preview) {
  let now = Date.now();
  return {
    pairId: preview.pairId,
    replacementPairId: preview.replacementPairId || null,
    profileUuid: selection.profileUuid,
    ownerScope: selection.ownerScope || preview.ownerScope || null,
    chromeRootId: selection.chromeDirectory.id,
    chromeRootTitle: typeof preview.chromeRootTitle === "string" && preview.chromeRootTitle
      ? preview.chromeRootTitle : (selection.chromeDirectory.title || "未命名目录"),
    appRootBookmarkId: preview.appRootBookmarkId || selection.appDirectory.id,
    appRootTitle: preview.appRootTitle || selection.appDirectory.name || "未命名目录",
    createdAt: now,
    updatedAt: now,
    lastError: null,
    copyAssociations: {},
    inFlight: null
  };
}

function normalizeReplacementPairId (value) {
  if (value == null || value === "") {
    return null;
  }
  if (typeof value !== "string" || !UUID_PATTERN.test(value)) {
    throw new Error("待替换目录对 id 无效");
  }
  return value;
}

async function requireReplacementPair (session, profileUuid, replacementPairId) {
  let pair = await getSyncPair(session.userId, replacementPairId);
  if (!pair || pair.profileUuid !== profileUuid) {
    throw new Error("待替换的同步目录对不存在或不属于当前配置文件");
  }
  return pair;
}

async function storeReplacementDraft (session, pair, draft) {
  pair.replacementDraft = cloneJson(draft);
  pair.replacementDraft.updatedAt = Date.now();
  pair.replacementError = null;
  pair.updatedAt = Date.now();
  await persistPairStatus(session, pair);
  return pair;
}

async function performReplacementHandoff (session, replacementPairId) {
  let pair = await getSyncPair(session.userId, replacementPairId);
  if (!pair) {
    throw new Error("待替换的同步目录对已不存在，请刷新状态");
  }
  if (!pair.replacementDraft) {
    throw new Error("目录替换草稿不存在，请重新选择目录");
  }
  pair.replacementAttempt = {
    newPairId: pair.replacementDraft.pairId,
    mode: pair.replacementDraft.mode,
    startedAt: Date.now()
  };
  pair.manualPaused = true;
  pair.pauseReason = "正在完成目录替换";
  pair.replacementError = null;
  pair.updatedAt = Date.now();
  await persistPairStatus(session, pair);
  try {
    // DELETE 是幂等的：响应丢失后重试仍会确认原配对已不存在。
    await requestServerUnpair(session, pair);
    pair.replacementUnpaired = true;
    pair.replacementAttempt = null;
    pair.replacementError = null;
    pair.pauseReason = "等待完成目录替换";
    pair.updatedAt = Date.now();
    await persistPairStatus(session, pair);
  } catch (err) {
    pair.replacementAttempt = null;
    pair.replacementUnpaired = false;
    pair.replacementError = safeErrorText(err);
    pair.pauseReason = "替换中断，请继续";
    pair.updatedAt = Date.now();
    await persistPairStatus(session, pair);
    throw err;
  }
}

async function resumeSyncReplacement (data, boundSession) {
  let session = await requireBoundSyncSession(boundSession);
  let profileUuid = await getOrCreateProfileUuid();
  let replacementPairId = normalizeReplacementPairId(data && data.pairId);
  let oldPair = await requireReplacementPair(session, profileUuid, replacementPairId);
  let draft = oldPair.replacementDraft;
  if (!draft || !UUID_PATTERN.test(String(draft.pairId || ""))) {
    throw new Error("目录替换草稿不存在，请重新选择目录");
  }
  await assertChromeRootNotReservedByOtherAccount(session, profileUuid, draft.chromeRootId);
  let completed = await getSyncPair(session.userId, draft.pairId);
  if (completed) {
    await finishReplacement(session, completed);
    return { ok: true, pair: sanitizePair(completed) };
  }
  if (draft.mode === "MERGE" && !oldPair.replacementUnpaired) {
    await performReplacementHandoff(session, replacementPairId);
  }
  let pending = await getPendingSyncPair(session.userId, draft.pairId);
  if (draft.mode === "MERGE") {
    if (pending) {
      return retrySyncPair({ pairId: pending.pairId }, session);
    }
    return startSyncPair(Object.assign({}, draft, {
      replacePairId: replacementPairId,
      pairId: draft.pairId
    }), session);
  }
  if (pending) {
    return retrySyncPair({ pairId: pending.pairId }, session);
  }
  return confirmFirstSync({ preview: cloneJson(draft.preview || draft) }, session);
}

async function finishReplacement (session, completedPair) {
  let replacementPairId = normalizeReplacementPairId(completedPair && completedPair.replacementPairId);
  if (!replacementPairId) {
    return;
  }
  let oldPair = await getSyncPair(session.userId, replacementPairId);
  if (!oldPair) {
    return;
  }
  await clearVal(pairKey(session.userId, replacementPairId));
  await clearVal(pendingKey(session.userId, replacementPairId));
  notifySyncStateChanged(replacementPairId);
}

async function completeBrowserOverwrite (session, pending, preview, accepted) {
  await assertActiveSession(session);
  let approvedChrome = firstSyncChromeRoot(preview);
  let pair = Object.assign({}, pending, {
    firstSyncPending: false,
    firstSyncMode: null,
    confirmationOperationId: null,
    confirmationFingerprint: null,
    confirmationAttempt: null,
    confirmationPreview: null,
    confirmationChromeSnapshot: null,
    needsFreshPreview: false,
    appRevision: null,
    items: itemsFromAppTree(accepted.tree),
    appBaseline: cloneJson(accepted.tree),
    // 必须保留批准时的浏览器来源快照；确认后新增的 Chrome 书签留待下一次普通同步传播。
    chromeBaseline: cloneJson(approvedChrome.children),
    chromeBaselineCompatibility: false,
    tree: cloneJson(accepted.tree),
    revision: accepted.revision,
    lastSyncedAt: Date.now(),
    lastSyncAttemptAt: Date.now(),
    syncStatus: "ready",
    lastSyncError: null,
    failedItems: [],
    failedAppIds: [],
    failedChromeIds: [],
    protectedChromeIds: [],
    retryCount: 0,
    nextRetryAt: null,
    autoRetry: false,
    operation: null,
    updatedAt: Date.now()
  });
  delete pair.lastError;
  await setVal(pairKey(session.userId, pair.pairId), pair);
  await clearVal(pendingKey(session.userId, pair.pairId));
  await finishReplacement(session, pair);
  notifySyncStateChanged(pair.pairId);
  await ensureSyncAlarm(session);
  return { ok: true, pair: sanitizePair(pair) };
}

async function prepareApplicationOverwrite (session, pending, preview, accepted) {
  let operationId = preview.operationId;
  let approvedChrome = firstSyncChromeRoot(preview);
  let operation = {
    operationId,
    phase: "chrome",
    direction: "KEEP_APP",
    inputRevision: preview.appRevision,
    appRevision: preview.appRevision,
    desiredTree: cloneJson(accepted.tree),
    appBaseline: cloneJson(accepted.tree),
    chromeBaseline: cloneJson(approvedChrome.children),
    chromeBaselineCompatibility: false,
    chromeInputSnapshot: cloneJson(approvedChrome),
    chromeCheckpoint: cloneJson(approvedChrome),
    chromeWriteIntent: null,
    acceptedRevision: accepted.revision,
    acceptedTree: cloneJson(accepted.tree),
    chromeApplySnapshot: cloneJson(approvedChrome),
    failedItems: [],
    failedAppIds: [],
    failedChromeIds: [],
    protectedChromeIds: [],
    finalizeOperationId: crypto.randomUUID(),
    finalizeInputRevision: accepted.revision,
    finalizeTree: cloneJson(accepted.tree),
    finalizeCopyAssociations: null,
    startedAt: Date.now()
  };
  pending = Object.assign({}, pending, {
    firstSyncPending: true,
    firstSyncMode: "KEEP_APP",
    confirmationOperationId: operationId,
    confirmationFingerprint: preview.fingerprint,
    confirmationAttempt: null,
    needsFreshPreview: false,
    items: itemsFromAppTree(accepted.tree),
    appBaseline: cloneJson(accepted.tree),
    chromeBaseline: cloneJson(approvedChrome.children),
    chromeBaselineCompatibility: false,
    tree: cloneJson(accepted.tree),
    revision: accepted.revision,
    appRevision: preview.appRevision,
    operation,
    lastSyncedAt: null,
    lastSyncAttemptAt: Date.now(),
    syncStatus: "running",
    lastSyncError: null,
    failedItems: [],
    failedAppIds: [],
    failedChromeIds: [],
    protectedChromeIds: [],
    retryCount: 0,
    nextRetryAt: null,
    autoRetry: false,
    updatedAt: Date.now()
  });
  delete pending.lastError;
  await setVal(pendingKey(session.userId, pending.pairId), pending);
  return applyFirstSyncChromePlan(session, pending);
}

async function resumeFirstSyncOverwrite (session, pending) {
  pending = normalizePairSyncData(pending);
  if (!pending.firstSyncPending || !pending.operation
      || pending.operation.direction && pending.operation.direction !== "KEEP_APP") {
    throw new Error("覆盖首次同步状态无效，请重新预览");
  }
  pending.lastError = null;
  pending.syncStatus = "running";
  pending.lastSyncAttemptAt = Date.now();
  pending.updatedAt = Date.now();
  await setVal(pendingKey(session.userId, pending.pairId), pending);
  return applyFirstSyncChromePlan(session, pending);
}

async function applyFirstSyncChromePlan (session, pending) {
  try {
    let operation = pending.operation;
    let chromeRoot = await getChromeDirectory(pending.chromeRootId);
    if (!chromeRoot) {
      throw new Error("Chrome 同步目录已不存在");
    }
    let checkpoint = requireChromeCheckpoint(operation);
    if (operation.chromeWriteIntent) {
      let recovered = await recoverChromeWriteIntent(session, pending, operation, chromeRoot, checkpoint);
      if (!recovered) {
        let error = new Error("Chrome 写入中断后状态不明确，已停止写入，请重新预览并确认");
        error.requiresFreshOverwritePreview = true;
        throw error;
      }
      chromeRoot = await getChromeDirectory(pending.chromeRootId);
      if (!chromeRoot) {
        throw new Error("Chrome 同步目录已不存在");
      }
      checkpoint = requireChromeCheckpoint(operation);
    }
    if (!sameChromeSubtrees(checkpoint.children || [], chromeRoot.children || [])) {
      let error = new Error("Chrome 书签在确认后发生变化，已停止覆盖，请重新预览并确认");
      error.requiresFreshOverwritePreview = true;
      throw error;
    }
    operation.phase = "chrome";
    operation.direction = "KEEP_APP";
    operation.appRevision = operation.appRevision || pending.appRevision || operation.acceptedRevision;
    pending.operation = operation;
    await persistActiveSync(session, pending);
    await assertFirstSyncApplicationUnchanged(session, pending, operation);

    let desiredTree = cloneJson(operation.acceptedTree);
    let responseMapping = buildMappingState(pending, desiredTree, chromeRoot);
    seedCopyAssociations(pending, chromeRoot, responseMapping);
    await assertActiveSession(session);
    await assertPairScopeDisjoint(session, pending);
    await reconcileChromeByServerResult(session, pending, desiredTree, pending.chromeRootId,
      chromeRoot, responseMapping, operation);
    await assertActiveSession(session);

    let movedRoot = await waitForChromeTree(pending.chromeRootId, desiredTree, []);
    if (!movedRoot) {
      throw new Error("Chrome 同步目录已不存在");
    }
    await moveChromeByDesiredTree(session, pending, operation, desiredTree, pending.chromeRootId,
      movedRoot, responseMapping);
    await assertActiveSession(session);
    // 删除是不可逆步骤：再次读取服务端权威应用内容和修订号，任何变化都重新预览确认。
    await assertFirstSyncApplicationUnchanged(session, pending, operation);
    await assertPairScopeDisjoint(session, pending);
    await removeObsoleteChromeNodes(session, pending, operation, desiredTree, pending.chromeRootId);
    await assertActiveSession(session);
    await orderChromeByDesiredTree(session, pending, operation, desiredTree, pending.chromeRootId);
    await assertActiveSession(session);

    let finalChrome = await waitForChromeTree(pending.chromeRootId, desiredTree, []);
    if (!finalChrome || !verifyChromeProjection(finalChrome, desiredTree, operation)) {
      throw new Error("Chrome 书签未达到确认的覆盖结果，请重试");
    }
    assertFirstSyncTreeChromeIds(desiredTree);
    operation.desiredTree = cloneJson(desiredTree);
    operation.acceptedTree = cloneJson(desiredTree);
    operation.finalizeTree = cloneJson(desiredTree);
    pending.operation = operation;
    pending.tree = cloneJson(desiredTree);
    pending.lastSyncError = null;
    pending.updatedAt = Date.now();
    await persistActiveSync(session, pending);
    return await finalizeFirstSyncOverwrite(session, pending, finalChrome, desiredTree);
  } catch (err) {
    pending.operation = pending.operation || null;
    pending.syncStatus = "retryable";
    pending.lastError = safeErrorText(err);
    pending.lastSyncError = pending.lastError;
    pending.lastSyncAttemptAt = Date.now();
    pending.updatedAt = Date.now();
    if (err && err.requiresFreshOverwritePreview) {
      pending.needsFreshPreview = true;
      await persistActiveSync(session, pending);
      return {
        ok: true,
        stale: true,
        preview: await refreshPendingApplicationPreview(session, pending)
      };
    }
    await persistActiveSync(session, pending);
    throw err;
  }
}

async function assertFirstSyncApplicationUnchanged (session, pending, operation) {
  // 首次覆盖的回执不是普通 apply 回执，只读取内容修订，避免按普通操作 id 解析。
  let state = await readAppSyncState(session, pending, null);
  if (typeof state.appRevision !== "string"
      || state.appRevision !== (operation.appRevision || pending.appRevision || operation.acceptedRevision)) {
    let error = new Error("应用书签在确认后发生变化，已停止覆盖，请重新预览并确认");
    error.requiresFreshOverwritePreview = true;
    throw error;
  }
}

async function refreshPendingApplicationPreview (session, pending) {
  let selection = await resolveFirstSyncSelection(session, {
    chromeRootId: pending.chromeRootId,
    appRootBookmarkId: pending.appRootBookmarkId,
    mode: "KEEP_APP"
  });
  let replacementPairId = normalizeReplacementPairId(pending.replacementPairId);
  await assertFirstSyncScope(session, selection, pending.pairId, replacementPairId);
  let payload = await requestOverwritePreview(session, selection, pending.pairId, "KEEP_APP",
    replacementPairId);
  return buildFirstSyncPreview(payload, selection, "KEEP_APP", pending.pairId,
    crypto.randomUUID(), replacementPairId);
}

function assertFirstSyncTreeChromeIds (nodes) {
  (Array.isArray(nodes) ? nodes : []).forEach(function (node) {
    if (!node || typeof node.chromeId !== "string" || node.chromeId === "") {
      throw new Error("Chrome 覆盖结果缺少稳定条目 id，请重试");
    }
    assertFirstSyncTreeChromeIds(node.children);
  });
}

async function finalizeFirstSyncOverwrite (session, pending, finalChrome, desiredTree) {
  let operation = pending.operation;
  if (!UUID_PATTERN.test(String(operation.finalizeOperationId || ""))) {
    operation.finalizeOperationId = crypto.randomUUID();
    pending.operation = operation;
    await persistActiveSync(session, pending);
  }
  await assertActiveSession(session);
  let response = await requestJson(bookmarkHost + "/bookmark/api/bookmark/sync/overwrite/finalize", {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "jwt-token": session.token
    },
    body: JSON.stringify({
      pairId: pending.pairId,
      profileUuid: pending.profileUuid,
      confirmationId: pending.confirmationOperationId,
      finalizeOperationId: operation.finalizeOperationId,
      tree: toApplySyncTree(desiredTree)
    })
  });
  if (response.code === -1) {
    await clearTokenIfCurrent(session);
    throw new Error("登录已失效，请重新登录");
  }
  if (response.code !== 1 || !response.data || typeof response.data.revision !== "string"
      || !Array.isArray(response.data.tree)) {
    let message = response.message || "首次同步完成登记失败，请重试";
    let error = new Error(message);
    if (message.indexOf("首次同步确认后发生变化") >= 0) {
      error.requiresFreshOverwritePreview = true;
    }
    throw error;
  }
  await assertActiveSession(session);
  let now = Date.now();
  let completed = Object.assign({}, pending, {
    firstSyncPending: false,
    firstSyncMode: null,
    confirmationOperationId: null,
    confirmationFingerprint: null,
    confirmationAttempt: null,
    confirmationPreview: null,
    confirmationChromeSnapshot: null,
    needsFreshPreview: false,
    appRevision: null,
    operation: null,
    items: itemsFromAppTree(response.data.tree),
    appBaseline: cloneJson(response.data.tree),
    chromeBaseline: cloneJson(finalChrome.children || []),
    chromeBaselineCompatibility: false,
    tree: cloneJson(response.data.tree),
    revision: response.data.revision,
    syncStatus: "ready",
    lastSyncError: null,
    failedItems: [],
    failedAppIds: [],
    failedChromeIds: [],
    protectedChromeIds: [],
    retryCount: 0,
    nextRetryAt: null,
    autoRetry: false,
    lastSyncedAt: now,
    lastSyncAttemptAt: now,
    updatedAt: now
  });
  delete completed.lastError;
  await setVal(pairKey(session.userId, completed.pairId), completed);
  await clearVal(pendingKey(session.userId, completed.pairId));
  await finishReplacement(session, completed);
  notifySyncStateChanged(completed.pairId);
  await ensureSyncAlarm(session);
  return { ok: true, pair: sanitizePair(completed) };
}

function toApplySyncTree (nodes) {
  return (Array.isArray(nodes) ? nodes : []).map(function (node) {
    let result = {
      appId: Number.isInteger(node.appId) ? node.appId : null,
      chromeId: node.chromeId ? String(node.chromeId) : null,
      title: typeof node.title === "string" ? node.title : "",
    };
    if (typeof node.url === "string") {
      result.url = node.url;
    } else {
      result.children = toApplySyncTree(node.children);
    }
    return result;
  });
}

async function retrySyncPair (data, boundSession) {
  let session = await requireBoundSyncSession(boundSession);
  if (!await hasBookmarksPermission()) {
    throw new Error("请先授权访问 Chrome 书签");
  }
  let pairId = data && typeof data.pairId === "string" ? data.pairId : "";
  let pending = await getPendingSyncPair(session.userId, pairId);
  let currentProfileUuid = await getOrCreateProfileUuid();
  if (!pending || pending.profileUuid !== currentProfileUuid) {
    throw new Error("没有可重试的同步请求");
  }
  await assertChromeRootNotReservedByOtherAccount(session, currentProfileUuid, pending.chromeRootId);
  if (pending.unpairing || pending.unpairPending) {
    throw new Error("解除配对尚未确认，请先重试解除");
  }
  pending.lastError = null;
  pending.updatedAt = Date.now();
  if (pending.firstSyncPending && pending.confirmationAttempt) {
    let attempt = pending.confirmationAttempt;
    return confirmFirstSync({ preview: cloneJson(attempt.preview) }, session);
  }
  if (pending.firstSyncPending && pending.needsFreshPreview) {
    await setVal(pendingKey(session.userId, pending.pairId), pending);
    return {
      ok: true,
      stale: true,
      preview: await refreshPendingApplicationPreview(session, pending)
    };
  }
  if (pending.firstSyncPending && pending.operation) {
    // 首次覆盖的注册表已经由确认事务锁定校验；继续重试不得把同一 pending 目录对判为自重叠。
    await setVal(pendingKey(session.userId, pending.pairId), pending);
    return resumeFirstSyncOverwrite(session, pending);
  }
  pending = await refreshPairScope(session, pending, false);
  if (pending.overlapPaused && pending.overlapResolved) {
    clearOverlapPause(pending);
  }
  if (!isPairEligible(pending)) {
    throw new Error(pairPauseMessage(pending) || "同步目录对已暂停，请恢复后重试");
  }
  await persistSyncState(session, pending);
  return mergePair(session, pending);
}

async function syncNow (data, boundSession) {
  let session = await requireBoundSyncSession(boundSession);
  if (!await hasBookmarksPermission()) {
    throw new Error("请先授权访问 Chrome 书签");
  }
  let pairId = data && typeof data.pairId === "string" ? data.pairId : "";
  if (pairId) {
    let pair = await getSyncPair(session.userId, pairId);
    let currentProfileUuid = await getOrCreateProfileUuid();
    if (!pair || pair.profileUuid !== currentProfileUuid) {
      throw new Error("尚未建立可同步的目录对");
    }
    return syncOnePair(session, pair, true);
  }
  return syncEligiblePairs(true, "manual", session);
}

async function syncEligiblePairs (manual, reason, boundSession) {
  let session = boundSession || await getSessionAccount();
  if (boundSession) {
    await assertSessionUnchanged(boundSession);
  }
  if (!session) {
    return {
      ok: false,
      authenticated: false,
      message: "请先登录签签世界",
      results: []
    };
  }
  if (!await hasBookmarksPermission()) {
    return {
      ok: false,
      authenticated: true,
      bookmarksPermission: false,
      message: "请先授权访问 Chrome 书签",
      results: []
    };
  }

  let profileUuid = await getOrCreateProfileUuid();
  let pairs;
  let scopeError;
  try {
    let snapshot = await getCurrentSnapshot(session.token);
    if (!snapshot) {
      await clearTokenIfCurrent(session);
      return {
        ok: false,
        authenticated: false,
        message: "登录已失效，请重新登录",
        results: []
      };
    }
    let scopeState = await refreshScopeStates(session.userId, profileUuid,
      buildAppDirectories(snapshot.treeData));
    pairs = scopeState.pairs;
  } catch (err) {
    await assertSessionUnchanged(session);
    scopeError = err;
    pairs = await getSyncPairs(session.userId, profileUuid);
  }
  let results = [];
  let now = Date.now();
  for (let pair of pairs) {
    if (!isPairEligible(pair)) {
      results.push({ ok: true, skipped: true, status: normalizePairStatus(pair),
        message: pairPauseMessage(pair), pair: sanitizePair(pair) });
      continue;
    }
    if (!manual && reason !== "session-resume" && !shouldPairAutoRun(pair, now)) {
      results.push({ ok: true, skipped: true, status: pair.syncStatus, pair: sanitizePair(pair) });
      continue;
    }
    if (scopeError) {
      await markPairFailure(session, pair, scopeError);
      results.push({ ok: false, message: safeErrorText(scopeError), pair: sanitizePair(pair) });
    } else {
      results.push(await syncOnePair(session, pair, manual));
    }
  }

  await ensureSyncAlarm(session);
  let failed = results.filter(function (result) {
    return !result || (!result.ok && !result.skipped);
  });
  let partial = results.filter(function (result) {
    return result && result.pair && result.pair.syncStatus === "partial";
  });
  let completed = results.filter(function (result) {
    return result && result.ok && !result.skipped;
  });
  let message;
  if (scopeError && results.length === 0) {
    message = safeErrorText(scopeError);
  } else if (failed.length > 0) {
    message = "已尝试 " + results.length + " 对目录，其中 " + failed.length + " 对同步失败";
  } else if (partial.length > 0) {
    message = "已处理 " + completed.length + " 对目录，其中 " + partial.length + " 对存在未同步条目";
  } else {
    message = "已完成 " + completed.length + " 对目录同步";
  }
  return {
    ok: !scopeError && failed.length === 0,
    reason: reason,
    results: results,
    failedCount: failed.length,
    partialCount: partial.length,
    message: message
  };
}

async function syncOnePair (session, pair, manual) {
  try {
    pair = await refreshPairScope(session, pair, true);
    if (!isPairEligible(pair)) {
      pair.updatedAt = Date.now();
      await persistPairStatus(session, pair);
      return {
        ok: true,
        skipped: true,
        status: normalizePairStatus(pair),
        message: pairPauseMessage(pair),
        pair: sanitizePair(pair)
      };
    }
    pair = normalizePairSyncData(pair);
    let retryItems = manual && Array.isArray(pair.failedItems) && pair.failedItems.length > 0;
    if (!retryItems && await isPairAlreadySynchronized(session, pair)) {
      await markPairNoOpComplete(session, pair);
      return { ok: true, pair: sanitizePair(pair) };
    }

    await markPairRunning(session, pair);
    for (let round = 0; round < 4; round++) {
      pair = normalizePairSyncData(pair);
      let result = await syncPairRound(session, pair);
      pair = result.pair;
      if (result.completed) {
        return {
          ok: true,
          partial: pair.syncStatus === "partial",
          pair: sanitizePair(pair)
        };
      }
    }
    throw new Error("两端在同步期间持续修改，请停止编辑后重试");
  } catch (err) {
    await markPairFailure(session, pair, err);
    return {
      ok: false,
      message: safeErrorText(err),
      pair: sanitizePair(pair)
    };
  }
}

async function isPairAlreadySynchronized (session, pair) {
  if (pair.operation || typeof pair.revision !== "string" || !Array.isArray(pair.chromeBaseline)) {
    return false;
  }
  let appState = await readAppSyncState(session, pair, null);
  let chromeRoot = await getChromeDirectory(pair.chromeRootId);
  if (!chromeRoot) {
    throw new Error("Chrome 同步目录已不存在");
  }
  return appState.revision === pair.revision
    && sameChromeSubtrees(pair.chromeBaseline, chromeRoot.children || []);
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
    if (!operation || (!accepted && appState.revision !== operation.inputRevision)) {
      // 只丢弃过时的写入计划。重算时沿用上次已接受的基线，不能回退到整轮同步前，
      // 否则已经提交的本地编辑会再次覆盖后来接受的应用修改。
      let baseline = operation || pair;
      let appBaseline = cloneJson(baseline.appBaseline);
      let chromeBaseline = cloneJson(baseline.chromeBaseline);
      let chromeBaselineCompatibility = Boolean(baseline.chromeBaselineCompatibility);
      let mapping = buildMappingState(pair, appState.tree, chromeRoot);
      seedCopyAssociations(pair, chromeRoot, mapping);
      let desiredTree = reconcileSyncTrees(pair, appBaseline, chromeBaseline,
        chromeBaselineCompatibility, appState.tree, chromeRoot, mapping, pendingDeletions);
      operation = createSyncOperation(appState.revision, desiredTree, appBaseline, chromeBaseline,
        chromeBaselineCompatibility, chromeRoot);
      operation.pendingAppDeletions = pendingDeletions;
      applyFailureIsolation(operation, appState.tree, chromeRoot, mapping);
      pair.operation = operation;
    } else if (accepted) {
      rememberAcceptedOperation(operation, accepted);
    }

    if (!accepted) {
      pair.lastSyncError = null;
      pair.updatedAt = Date.now();
      // 操作 id 与原始输入必须在请求前落盘，响应丢失后不能重新生成。
      await persistActiveSync(session, pair);
      await assertActiveSession(session);
      await assertPairScopeDisjoint(session, pair);
      let response = await applyAppSyncState(session, pair, operation, []);
      rememberAcceptedOperation(operation, response);
      pair.updatedAt = Date.now();
      await persistActiveSync(session, pair);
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
      await persistActiveSync(session, pair);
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
    applyFailureIsolation(operation, latestState.tree, liveRoot, mapping);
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
  await persistActiveSync(session, pair);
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
  applyFailureIsolation(replacement, state.tree, chromeRoot, mapping);
  pair.items = mapping.appToChrome;
  pair.operation = replacement;
  pair.lastSyncError = null;
  pair.updatedAt = Date.now();
  await persistActiveSync(session, pair);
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
    failedItems: [],
    failedAppIds: [],
    failedChromeIds: [],
    protectedChromeIds: [],
    finalizeOperationId: null,
    finalizeInputRevision: null,
    finalizeTree: null,
    finalizeCopyAssociations: null,
    startedAt: Date.now()
  };
}

function isolateUnrepresentableLeaves (desiredTree, appCurrentTree, chromeRoot, mapping) {
  let appCurrent = flattenAppTree(appCurrentTree, mapping);
  let chromeCurrent = flattenChromeTree(chromeRoot.children || [], mapping);
  let chromeIndex = indexChromeSubtree(chromeRoot);
  let failures = [];
  let failedAppIds = new Set();
  let failedChromeIds = new Set();
  let protectedChromeIds = new Set();
  let frozenAppLeaves = [];
  let outputByAppId = new Map();

  function protectChromeSubtree (chromeId, unmappedParent) {
    let node = chromeIndex.nodes.get(String(chromeId));
    if (!node) {
      protectedChromeIds.add(String(chromeId));
      return;
    }
    protectedChromeIds.add(String(node.id));
    (Array.isArray(node.children) ? node.children : []).forEach(function (child) {
      // 整棵跳过未配对的新目录时，遗漏已有映射的子项会被服务端当作删除。
      if (unmappedParent && mapping.chromeToApp[String(child.id)]) {
        throw new Error("超长标题的新目录中含已同步条目，请缩短目录名称或移出这些条目后重试");
      }
      protectChromeSubtree(child.id, unmappedParent);
    });
  }

  function addFailure (side, key, appNode, chromeNode, reason, code) {
    let appId = appNode && Number.isInteger(appNode.appId) ? appNode.appId : null;
    let chromeId = chromeNode && chromeNode.chromeId ? String(chromeNode.chromeId) : null;
    let source = side === "app" ? appNode : chromeNode;
    let title = source ? source.title : "未命名条目";
    let url = source ? source.url : null;
    let fingerprint = fingerprintFailedItem(side, appId, chromeId, title, url);
    failures.push(sanitizeFailedItems([{
      id: side + ":" + key,
      side: side,
      appId: appId,
      chromeId: chromeId,
      title: title,
      reason: reason,
      code: code,
      fingerprint: fingerprint
    }])[0]);
    if (appId != null) {
      failedAppIds.add(String(appId));
    }
    if (chromeId) {
      failedChromeIds.add(chromeId);
      protectedChromeIds.add(chromeId);
    }
  }

  function visit (nodes) {
    let result = [];
    (Array.isArray(nodes) ? nodes : []).forEach(function (node) {
      let appId = Number.isInteger(node.appId) ? node.appId : null;
      let chromeId = node.chromeId ? String(node.chromeId) : (appId != null ? mapping.appToChrome[String(appId)] : null);
      let mappedAppId = chromeId ? mapping.chromeToApp[chromeId] : null;
      let key = chromeId && mappedAppId ? "m:" + chromeId : chromeId ? "c:" + chromeId
        : appId != null ? "a:" + appId : "";
      let appNode = appCurrent[key] || null;
      let chromeNode = chromeCurrent[key] || null;
      // 失败项也出现在上次 Chrome 快照中，重试时合并结果可能已选用应用旧值。
      // 按 Chrome 实际内容判断是否仍超限，避免用旧值覆盖尚未修正的本地输入。
      let titleTooLong = chromeNode && countCodePoints(chromeNode.title) > APP_MAX_TITLE_CODE_POINTS;
      let urlTooLarge = chromeNode && typeof chromeNode.url === "string"
        && utf8ByteLength(chromeNode.url) > APP_MAX_URL_BYTES;
      let chromeBadValue = titleTooLong || urlTooLarge;

      if (chromeNode && chromeBadValue && !appNode) {
        addFailure("chrome", key || ("c:" + chromeNode.chromeId), null, chromeNode,
          titleTooLong ? "书签标题超过签签世界 2000 字符限制" : "书签网址超过签签世界存储限制",
          titleTooLong ? "app_title_too_long" : "app_url_too_large");
        protectChromeSubtree(chromeNode.chromeId, true);
        return;
      }

      let output = Object.assign({}, node);
      if (chromeNode && chromeBadValue && appNode) {
        if (titleTooLong) {
          output.title = appNode.title;
        }
        if (urlTooLarge) {
          output.url = appNode.url;
        }
        if (Array.isArray(output.children)) {
          output.children = visit(output.children);
        }
        addFailure("chrome", key, appNode, chromeNode,
          titleTooLong ? "书签标题超过签签世界 2000 字符限制" : "书签网址超过签签世界存储限制",
          titleTooLong ? "app_title_too_long" : "app_url_too_large");
        protectChromeSubtree(chromeNode.chromeId);
      } else if (Array.isArray(output.children)) {
        output.children = visit(output.children);
      }

      let appUrl = output.url;
      if (appNode && !failedAppIds.has(String(appId)) && typeof appUrl === "string"
          && !isChromeRepresentableUrl(appUrl)) {
        addFailure("app", key, appNode, chromeNode,
          'Chrome 无法保存该书签网址“' + shortenText(appUrl, 80) + '”',
          "chrome_url_invalid");
        output.title = appNode.title;
        output.url = appNode.url;
        frozenAppLeaves.push({ node: appNode, output, parent: result });
      }
      if (appId != null) {
        outputByAppId.set(appId, output);
      }
      result.push(output);
    });
    return result;
  }

  let tree = visit(desiredTree);
  frozenAppLeaves.forEach(function (leaf) {
    let appParent = appCurrent[leaf.node.parentKey];
    let outputParent = appParent ? outputByAppId.get(appParent.appId) : null;
    let siblings = appParent ? outputParent && outputParent.children : tree;
    if (!Array.isArray(siblings)) {
      throw new Error("无法保留失败书签的原目录，请处理目录冲突后重试");
    }
    if (siblings !== leaf.parent) {
      leaf.parent.splice(leaf.parent.indexOf(leaf.output), 1);
      siblings.splice(leaf.node.order, 0, leaf.output);
    }
  });
  return {
    tree: tree,
    failures: sanitizeFailedItems(failures),
    failedAppIds: Array.from(failedAppIds),
    failedChromeIds: Array.from(failedChromeIds),
    protectedChromeIds: Array.from(protectedChromeIds)
  };
}

function applyFailureIsolation (operation, appCurrentTree, chromeRoot, mapping) {
  let isolation = isolateUnrepresentableLeaves(operation.desiredTree, appCurrentTree,
    chromeRoot, mapping);
  operation.desiredTree = isolation.tree;
  operation.failedItems = isolation.failures;
  operation.failedAppIds = isolation.failedAppIds;
  operation.failedChromeIds = isolation.failedChromeIds;
  operation.protectedChromeIds = isolation.protectedChromeIds;
  return operation;
}

function addOperationItemFailure (operation, pair, node, side, reason, code) {
  let appId = node && Number.isInteger(node.appId) ? node.appId : null;
  let chromeId = node && node.chromeId ? String(node.chromeId) : null;
  let key = chromeId ? "m:" + chromeId : appId != null ? "a:" + appId : "item";
  let item = sanitizeFailedItems([{
    id: side + ":" + key,
    side: side,
    appId: appId,
    chromeId: chromeId,
    title: node && node.title || "未命名条目",
    reason: reason,
    code: code,
    fingerprint: fingerprintFailedItem(side, appId, chromeId,
      node && node.title, node && node.url)
  }])[0];
  let failures = Array.isArray(operation.failedItems) ? operation.failedItems.slice() : [];
  failures = failures.filter(function (failure) {
    return failure.id !== item.id && failure.fingerprint !== item.fingerprint;
  });
  failures.push(item);
  operation.failedItems = sanitizeFailedItems(failures);
  operation.failedAppIds = uniqueStrings((operation.failedAppIds || []).concat(appId == null ? [] : [String(appId)]));
  operation.failedChromeIds = uniqueStrings((operation.failedChromeIds || []).concat(chromeId == null ? [] : [chromeId]));
  operation.protectedChromeIds = uniqueStrings((operation.protectedChromeIds || []).concat(chromeId == null ? [] : [chromeId]));
}

function operationFailureSets (operation) {
  return {
    appIds: new Set((operation && operation.failedAppIds || []).map(String)),
    chromeIds: new Set((operation && operation.failedChromeIds || []).map(String)),
    protectedChromeIds: new Set((operation && operation.protectedChromeIds || []).map(String))
  };
}

function uniqueStrings (values) {
  return Array.from(new Set((values || []).map(String)));
}

function fingerprintFailedItem (side, appId, chromeId, title, url) {
  let text = [side, appId == null ? "" : appId, chromeId || "", title || "", url || ""].join("\u0000");
  let hash = 2166136261;
  for (let index = 0; index < text.length; index++) {
    hash ^= text.charCodeAt(index);
    hash = Math.imul(hash, 16777619);
  }
  return side + ":" + (appId == null ? "" : appId) + ":" + (chromeId || "") + ":"
    + (hash >>> 0).toString(16);
}

function countCodePoints (value) {
  return Array.from(String(value || "")).length;
}

function utf8ByteLength (value) {
  return new TextEncoder().encode(String(value || "")).length;
}

function isChromeRepresentableUrl (value) {
  if (typeof value !== "string" || value.trim() === "") {
    return false;
  }
  try {
    let parsed = new URL(value);
    return /^[a-z][a-z0-9+.-]*:$/i.test(parsed.protocol)
      && parsed.protocol.toLowerCase() !== "javascript:"
      && parsed.protocol.toLowerCase() !== "data:";
  } catch (err) {
    return false;
  }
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
  await persistActiveSync(session, pair);
}

async function finishChromeWrite (session, pair, operation, intent) {
  // 原生回调已确认写入。只把本次写入记入检查点，随后读到的差异属于并发修改。
  let expected = expectedChromeAfterIntent(requireChromeCheckpoint(operation), intent, pair);
  if (intent.kind === "create") {
    // 条目可能在回读前就被删除。即使清除了复制记录，也要保留对应关系以传播删除。
    pair.items[String(intent.appId)] = String(intent.chromeId);
    pair.inFlight = null;
  }
  operation.chromeCheckpoint = expected;
  operation.chromeWriteIntent = null;
  pair.operation = operation;
  pair.updatedAt = Date.now();
  await persistActiveSync(session, pair);

  let liveRoot = await getChromeDirectory(pair.chromeRootId);
  if (!liveRoot) {
    throw new Error("Chrome 同步目录已不存在");
  }
  if (!sameChromeSubtrees(expected.children || [], liveRoot.children || [])) {
    let difference = firstChromeTreeDifference(expected.children || [], liveRoot.children || []);
    let err = createRetryableSyncError("Chrome 写入期间出现新的书签修改（" + intent.kind
      + (difference ? "：" + difference : "") + "），已保留两端内容，请重试", "chrome_changed");
    err.requiresFreshOverwritePreview = Boolean(pair.firstSyncPending);
    throw err;
  }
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
  await persistActiveSync(session, pair);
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
  // Chrome 会将裸域名补成以 / 结尾的网址。检查点也要使用浏览器表示，
  // 否则重算时会把这处格式差异当成本地编辑。
  let url = typeof intent.url === "string" ? normalizedBrowserUrl(intent.url) : null;
  if (intent.kind === "update") {
    let found = findChromeNode(root.children || [], intent.chromeId);
    if (!found) {
      throw new Error("Chrome 待更新条目已不存在，请重试");
    }
    found.node.title = typeof intent.title === "string" ? intent.title : "";
    if (url !== null) {
      found.node.url = url;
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
    if (url !== null) {
      node.url = url;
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
  let failureSets = operationFailureSets(operation);
  if (!sameChromeSubtrees(checkpoint.children || [], chromeRoot.children || [])) {
    throw new Error("Chrome 书签在同步写入前发生变化，已保留两端内容，请重试");
  }
  let responseMapping = buildMappingState(pair, desiredTree, chromeRoot);
  seedCopyAssociations(pair, chromeRoot, responseMapping);
  await assertPairScopeDisjoint(session, pair);
  await reconcileChromeByServerResult(session, pair, desiredTree, pair.chromeRootId,
    chromeRoot, responseMapping, operation);
  await assertActiveSession(session);
  failureSets = operationFailureSets(operation);

  let movedRoot = await waitForChromeTree(pair.chromeRootId, desiredTree, failureSets.appIds);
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

  failureSets = operationFailureSets(operation);
  let finalChrome = await waitForChromeTree(pair.chromeRootId, desiredTree, failureSets.appIds);
  if (!finalChrome || !verifyChromeProjection(finalChrome, desiredTree, operation)) {
    throw new Error("Chrome 书签未达到同步结果，请重试");
  }
  let finalCheckpoint = requireChromeCheckpoint(operation);
  if (!sameChromeSubtrees(finalCheckpoint.children || [], finalChrome.children || [])) {
    throw new Error("Chrome 书签在同步写入后发生变化，已保留两端内容，请重试");
  }
  seedCopyAssociations(pair, finalChrome, responseMapping);
  let associations = buildCopyAssociationBodies(pair, finalChrome).filter(function (item) {
    return !failureSets.appIds.has(String(item.appBookmarkId));
  });
  operation.phase = "finalize";
  operation.finalizeOperationId = operation.finalizeOperationId || crypto.randomUUID();
  operation.finalizeInputRevision = operation.acceptedRevision;
  operation.finalizeTree = cloneJson(desiredTree);
  operation.finalizeCopyAssociations = cloneJson(associations);
  pair.operation = operation;
  pair.updatedAt = Date.now();
  await persistActiveSync(session, pair);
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
  let failureSets = operationFailureSets(operation);
  let finalRoot = await waitForChromeTree(pair.chromeRootId, latestAccepted.tree, failureSets.appIds);
  if (!finalRoot || !verifyChromeProjection(finalRoot, latestAccepted.tree, operation)) {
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
    await persistActiveSync(session, pair);
    return { completed: false, pair };
  }

  let now = Date.now();
  let failures = sanitizeFailedItems(operation.failedItems);
  let completed = Object.assign({}, pair, {
    appBaseline: cloneJson(latestAccepted.tree),
    chromeBaseline: cloneJson(requireChromeCheckpoint(operation).children || []),
    chromeBaselineCompatibility: false,
    tree: cloneJson(latestAccepted.tree),
    revision: latestAccepted.revision,
    items: itemsFromAppTree(latestAccepted.tree),
    copyAssociations: {},
    operation: null,
    failedItems: failures,
    failedAppIds: [],
    failedChromeIds: [],
    protectedChromeIds: [],
    syncStatus: failures.length > 0 ? "partial" : "ready",
    lastSyncError: null,
    lastSyncAttemptAt: now,
    lastSyncedAt: failures.length > 0 ? (pair.lastSyncedAt || null) : now,
    nextRetryAt: null,
    autoRetry: false,
    retryCount: 0,
    updatedAt: now
  });
  await setVal(pairKey(session.userId, completed.pairId), completed);
  notifySyncStateChanged(completed.pairId);
  return { completed: true, pair: completed };
}

async function replanAfterFinalizeStale (session, pair, state, accepted) {
  // 最终登记尚未提交时，首次回执还不含新副本的 Chrome id。使用待登记的树，
  // 这样即使本地已删除副本，重算时也能识别它和应用书签的对应关系。
  let appBaseline = accepted ? accepted.tree : pair.operation.finalizeTree || pair.operation.acceptedTree;
  let checkpoint = requireChromeCheckpoint(pair.operation);
  pair.appBaseline = cloneJson(appBaseline);
  pair.chromeBaseline = cloneJson(checkpoint.children || []);
  pair.chromeBaselineCompatibility = false;
  pair.tree = cloneJson(appBaseline);
  pair.items = itemsFromAppTree(appBaseline);
  pair.operation = null;
  pair.lastSyncError = null;
  pair.updatedAt = Date.now();
  await persistActiveSync(session, pair);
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
    await clearTokenIfCurrent(session);
    throw new Error("登录已失效，请重新登录");
  }
  if (response.code !== 1 || !response.data || typeof response.data.revision !== "string"
      || !Array.isArray(response.data.tree)) {
    throw new Error(response.message || "读取应用同步状态失败，请重试");
  }
  return response.data;
}

async function applyAppSyncState (session, pair, operation, copyAssociations) {
  await assertActiveSession(session);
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
    await clearTokenIfCurrent(session);
    throw new Error("登录已失效，请重新登录");
  }
  if (response.code !== 1 || !response.data || typeof response.data.revision !== "string"
      || !Array.isArray(response.data.tree)) {
    if (response.message === "应用书签已在其他位置更新，请重新同步") {
      throw createRetryableSyncError(response.message, "stale_revision");
    }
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
  pair.failedItems = sanitizeFailedItems(pair.failedItems);
  pair.syncStatus = normalizePairStatus(pair);
  if (!Array.isArray(pair.failedAppIds)) {
    pair.failedAppIds = [];
  }
  if (!Array.isArray(pair.failedChromeIds)) {
    pair.failedChromeIds = [];
  }
  if (!Array.isArray(pair.protectedChromeIds)) {
    pair.protectedChromeIds = [];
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
      pair.operation.failedItems = sanitizeFailedItems(pair.operation.failedItems);
      pair.operation.failedAppIds = Array.isArray(pair.operation.failedAppIds) ? pair.operation.failedAppIds : [];
      pair.operation.failedChromeIds = Array.isArray(pair.operation.failedChromeIds) ? pair.operation.failedChromeIds : [];
      pair.operation.protectedChromeIds = Array.isArray(pair.operation.protectedChromeIds) ? pair.operation.protectedChromeIds : [];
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
  let failureSets = operationFailureSets(operation);

  async function visit (desiredNodes, currentParentId) {
    for (let node of desiredNodes) {
      await assertActiveSession(session);
      let chromeId = node.chromeId ? String(node.chromeId) : (node.appId != null ? mapping.appToChrome[String(node.appId)] : null);
      if ((node.appId != null && failureSets.appIds.has(String(node.appId)))
          || (chromeId && failureSets.chromeIds.has(String(chromeId)))) {
        // 单项不可表示时保留原记录和已有对应关系，不尝试创建或覆盖。
        continue;
      }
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
        try {
          chromeId = String(await createChromeCopyWithIntent(session, pair, currentParentId, node, operation));
        } catch (err) {
          if (!err || !err.permanentItemFailure) {
            throw err;
          }
          let recoveredId = await recoverPermanentChromeCreateFailure(session, pair, operation, node, err);
          if (!recoveredId) {
            addOperationItemFailure(operation, pair, node, "app",
              'Chrome 无法创建该书签：' + safeErrorText(err), "chrome_create_rejected");
            pair.operation = operation;
            pair.updatedAt = Date.now();
            await persistActiveSync(session, pair);
            continue;
          }
          chromeId = recoveredId;
        }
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
  let failureSets = operationFailureSets(operation);
  function visit (desiredNodes, parentId) {
    return desiredNodes.reduce(function (promise, node) {
      return promise.then(async function () {
        let chromeId = node.chromeId ? String(node.chromeId) : mapping.appToChrome[String(node.appId)];
        let failed = (node.appId != null && failureSets.appIds.has(String(node.appId)))
          || (chromeId && failureSets.chromeIds.has(String(chromeId)));
        let currentNode = chromeId ? await getChromeNodeStable(chromeId) : null;
        if (!currentNode && !failed && !node.appId) {
          throw new Error("期望同步的 Chrome 条目已不在所选目录内，请重试");
        }
        if (!failed && !currentNode) {
          throw new Error("期望同步的 Chrome 条目已不在所选目录内，请重试");
        }
        if (!failed) {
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
            try {
              await updateChromeNode(session, chromeId, node);
              await finishChromeWrite(session, pair, operation, intent);
            } catch (err) {
              if (!err || !err.permanentItemFailure) {
                throw err;
              }
              let applied = await settleFailedChromeIntent(session, pair, operation, intent);
              if (!applied) {
                addOperationItemFailure(operation, pair, node, "app",
                  'Chrome 无法更新该书签：' + safeErrorText(err), "chrome_update_rejected");
                pair.operation = operation;
                pair.updatedAt = Date.now();
                await persistActiveSync(session, pair);
                failed = true;
              }
            }
          }
          if (!failed && String(currentNode.parentId) !== String(parentId)) {
            await assertChromeParentChain(parentId, rootId);
            let intent = { kind: "move", chromeId: String(chromeId), parentId: String(parentId), index: null };
            await beginChromeWrite(session, pair, operation, intent);
            await moveChromeNode(session, chromeId, parentId);
            await finishChromeWrite(session, pair, operation, intent);
          }
        }
        if (chromeId && Array.isArray(node.children) && node.children.length > 0) {
          await visit(node.children, chromeId);
        }
      });
    }, Promise.resolve());
  }
  await visit(nodes, rootId);
}

async function settleFailedChromeIntent (session, pair, operation, intent) {
  let liveRoot = await getChromeDirectory(pair.chromeRootId);
  if (!liveRoot) {
    throw new Error("Chrome 同步目录已不存在");
  }
  let checkpoint = requireChromeCheckpoint(operation);
  let applied = chromeIntentWasApplied(intent, checkpoint, liveRoot, pair);
  if (applied === null) {
    throw new Error("Chrome 书签在中断写入后状态不明确，已保留两端内容，请重试");
  }
  if (applied) {
    operation.chromeCheckpoint = expectedChromeAfterIntent(checkpoint, intent, pair);
  }
  operation.chromeWriteIntent = null;
  pair.operation = operation;
  pair.updatedAt = Date.now();
  await persistActiveSync(session, pair);
  return applied;
}

async function removeObsoleteChromeNodes (session, pair, operation, desiredNodes, rootId) {
  let desiredIds = new Set();
  let failureSets = operationFailureSets(operation);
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
    if (id === String(rootId) || desiredIds.has(id)
        || failureSets.chromeIds.has(id) || failureSets.protectedChromeIds.has(id)) {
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
    await removeChromeNode(session, candidate.id);
    await finishChromeWrite(session, pair, operation, intent);
  }
}

async function orderChromeByDesiredTree (session, pair, operation, desiredNodes, rootId) {
  let failureSets = operationFailureSets(operation);
  async function applyOrder (nodes, parentId) {
    let eligible = nodes.filter(function (node) {
      return !failureSets.appIds.has(String(node.appId))
        && !failureSets.chromeIds.has(String(node.chromeId));
    });
    let desiredIds = eligible.map(function (node) { return String(node.chromeId); });
    let currentIds = (await getChromeChildren(parentId)).map(function (node) { return String(node.id); });
    function eligibleIds () {
      return currentIds.filter(function (id) { return !failureSets.protectedChromeIds.has(id); });
    }
    let currentEligible = eligibleIds();
    for (let i = 0; i < desiredIds.length; i++) {
      let currentId = currentEligible[i];
      if (currentId && currentId !== desiredIds[i]) {
        let index = currentIds.indexOf(currentId);
        let intent = { kind: "move", chromeId: desiredIds[i], parentId: String(parentId), index };
        await beginChromeWrite(session, pair, operation, intent);
        await moveChromeNode(session, desiredIds[i], parentId, index);
        await finishChromeWrite(session, pair, operation, intent);
        currentIds = (await getChromeChildren(parentId)).map(function (node) { return String(node.id); });
        currentEligible = eligibleIds();
      }
    }
    if (currentEligible.join("\u0000") !== desiredIds.join("\u0000")) {
      throw new Error("Chrome 书签排序未达到同步结果，请重试");
    }
    for (let node of eligible) {
      if (Array.isArray(node.children) && node.children.length > 0) {
        await applyOrder(node.children, String(node.chromeId));
      }
    }
  }
  await applyOrder(desiredNodes, rootId);
}

function verifyChromeProjection (chromeRoot, desiredNodes, operation) {
  let rootId = String(chromeRoot.id);
  let failureSets = operationFailureSets(operation);
  let expected = new Map();
  let expectedChildren = new Map();

  function collect (nodes, parentId) {
    let childIds = [];
    (Array.isArray(nodes) ? nodes : []).forEach(function (node) {
      let chromeId = node.chromeId ? String(node.chromeId) : null;
      if ((node.appId != null && failureSets.appIds.has(String(node.appId)))
          || (chromeId && failureSets.chromeIds.has(chromeId))) {
        return;
      }
      if (!chromeId) {
        expected.set("", null);
        return;
      }
      expected.set(chromeId, { node: node, parentId: String(parentId) });
      childIds.push(chromeId);
      collect(node.children, chromeId);
    });
    expectedChildren.set(String(parentId), childIds);
  }

  collect(desiredNodes, rootId);
  if (expected.has("")) {
    return false;
  }
  let actual = indexChromeSubtree(chromeRoot);
  for (let entry of expected) {
    let chromeId = entry[0];
    let item = entry[1];
    let live = actual.nodes.get(chromeId);
    if (!live || String(actual.parents.get(chromeId)) !== item.parentId
        || (typeof live.title === "string" ? live.title : "") !== item.node.title
        || (typeof live.url === "string") !== (typeof item.node.url === "string")) {
      return false;
    }
    if (typeof item.node.url === "string" && !sameBrowserUrl(live.url, item.node.url)) {
      return false;
    }
  }

  let unexpected = false;
  actual.nodes.forEach(function (node, chromeId) {
    if (chromeId === rootId || expected.has(chromeId)
        || failureSets.protectedChromeIds.has(chromeId)) {
      return;
    }
    unexpected = true;
  });
  if (unexpected) {
    return false;
  }

  for (let entry of expectedChildren) {
    let parentId = entry[0];
    let expectedIds = entry[1];
    let liveChildren = (actual.nodes.get(parentId) || {}).children || [];
    let liveExpectedIds = liveChildren.map(function (node) {
      return String(node.id);
    }).filter(function (id) {
      return expected.has(id) && expected.get(id).parentId === parentId;
    });
    if (liveExpectedIds.join("\u0000") !== expectedIds.join("\u0000")) {
      return false;
    }
  }
  return true;
}

async function updateChromeNode (session, chromeId, node) {
  await assertActiveSession(session);
  return new Promise(function (resolve, reject) {
    let changes = { title: typeof node.title === "string" ? node.title : "" };
    if (typeof node.url === "string") {
      changes.url = node.url;
    }
    chrome.bookmarks.update(String(chromeId), changes, function (updated) {
      if (chrome.runtime.lastError || !updated) {
        let detail = chrome.runtime.lastError && chrome.runtime.lastError.message
          ? chrome.runtime.lastError.message : "";
        let err = new Error("更新 Chrome 书签失败" + (detail ? "（" + detail + "）" : ""));
        err.permanentItemFailure = isPermanentChromeItemError(detail);
        reject(err);
        return;
      }
      resolve(updated);
    });
  });
}

async function waitForChromeTree (rootId, nodes, ignoredAppIds) {
  let root = null;
  let ignored = ignoredAppIds instanceof Set ? ignoredAppIds : new Set(Array.from(ignoredAppIds || []).map(String));
  for (let attempt = 0; attempt < 50; attempt++) {
    root = await getChromeDirectory(rootId);
    if (root) {
      let index = indexChromeSubtree(root);
      let complete = true;
      function visit (items) {
        (Array.isArray(items) ? items : []).forEach(function (node) {
          if (node.appId != null && ignored.has(String(node.appId))) {
            return;
          }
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

async function moveChromeNode (session, chromeId, parentId, index) {
  await assertActiveSession(session);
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

async function removeChromeNode (session, chromeId) {
  await assertActiveSession(session);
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
      await clearTokenIfCurrent(session);
      throw new Error("登录已失效，请重新登录");
    }
    if (response.code !== 1 || !response.data || !Array.isArray(response.data.tree)) {
      throw new Error(response.message || "同步合并失败，请重试");
    }

    await assertActiveSession(session);
    let items = {};
    // 只把已提交的 Chrome 输入和本次创建的副本纳入基线。复制期间的用户编辑
    // 属于下一次增量，若直接取完成时的实况作为基线，这些编辑会被旧快照覆盖。
    let chromeBaseline = toChromeSyncTree(chromeRoot.children || []);
    await createMissingChromeNodes(session, pending, pending.chromeRootId, response.data.tree, items, chromeBaseline);
    await assertActiveSession(session);
    let liveChromeRoot = await getChromeDirectory(pending.chromeRootId);
    if (!liveChromeRoot) {
      throw new Error("Chrome 同步目录已不存在");
    }
    let appBaseline = hydrateAppTreeWithItems(response.data.tree, items);
    let pair = Object.assign({}, pending, {
      items,
      appBaseline,
      chromeBaseline,
      chromeBaselineCompatibility: false,
      tree: appBaseline,
      createdAt: pending.createdAt || Date.now(),
      lastSyncedAt: Date.now(),
      lastSyncAttemptAt: Date.now(),
      syncStatus: "ready",
      lastSyncError: null,
      failedItems: [],
      failedAppIds: [],
      failedChromeIds: [],
      protectedChromeIds: [],
      retryCount: 0,
      nextRetryAt: null,
      autoRetry: false,
      updatedAt: Date.now(),
      lastError: null
    });
    await setVal(pairKey(session.userId, pending.pairId), pair);
    await clearVal(pendingKey(session.userId, pending.pairId));
    await finishReplacement(session, pair);
    notifySyncStateChanged(pending.pairId);
    await ensureSyncAlarm(session);
    if (!sameChromeSubtrees(chromeBaseline, liveChromeRoot.children)
        || !verifyChromeProjection(liveChromeRoot, appBaseline)) {
      // 沿用增量同步的顺序和冲突规则，先完成对齐再向设置页报告结果。
      return syncOnePair(session, pair, true);
    }
    return {
      ok: true,
      pair: sanitizePair(pair)
    };
  } catch (err) {
    pending.lastError = err && err.message ? err.message : "同步失败，请重试";
    pending.updatedAt = Date.now();
    await persistSyncState(session, pending);
    throw err;
  }
}

async function createMissingChromeNodes (session, pending, parentId, nodes, items, baseline) {
  let byId = new Map(baseline.map(function (node) { return [node.id, node]; }));
  for (let node of nodes) {
    await assertActiveSession(session);
    let chromeId = typeof node.chromeId === "string" && node.chromeId ? node.chromeId : null;
    if (chromeId) {
      await assertChromeNodeAtPosition(chromeId, parentId, pending.chromeRootId, node.url == null);
    } else {
      chromeId = await createChromeCopyWithIntent(session, pending, parentId, node);
      let copy = { id: chromeId, title: node.title };
      if (typeof node.url === "string") {
        copy.url = normalizedBrowserUrl(node.url);
      } else {
        copy.children = [];
      }
      baseline.push(copy);
      byId.set(chromeId, copy);
    }
    items[String(node.appId)] = chromeId;
    if (Array.isArray(node.children) && node.children.length > 0) {
      await assertActiveSession(session);
      await assertChromeNodeAtPosition(chromeId, parentId, pending.chromeRootId, true);
      await createMissingChromeNodes(session, pending, chromeId, node.children, items, byId.get(chromeId).children);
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
    await persistSyncState(session, pending);
  }
  await assertChromeParentChain(parentId, pending.chromeRootId);
  let created = await createChromeBookmark(session, parentId, node);
  intent.chromeId = String(created.id);
  if (Number.isInteger(created.index)) {
    intent.index = created.index;
  }
  pending.copyAssociations[String(node.appId)] = {
    chromeId: String(created.id),
    chromeParentId: parentId
  };
  pending.updatedAt = Date.now();
  // 对应关系和写入结果一起落盘，退出或切换账号后仍能识别已创建的条目。
  if (operation) {
    await finishChromeWrite(session, pending, operation, intent);
  } else {
    pending.inFlight = null;
    await persistSyncState(session, pending);
  }
  await assertChromeNodeAtPosition(String(created.id), parentId, pending.chromeRootId, node.url == null);
  return String(created.id);
}

async function recoverPermanentChromeCreateFailure (session, pair, operation, node, err) {
  let root = await getChromeDirectory(pair.chromeRootId);
  if (!root) {
    throw new Error("Chrome 同步目录已不存在");
  }
  await reconcilePendingCopies(session, pair, root);
  let association = pair.copyAssociations && pair.copyAssociations[String(node.appId)];
  if (!association || !association.chromeId) {
    operation.chromeWriteIntent = null;
    pair.operation = operation;
    pair.updatedAt = Date.now();
    await persistActiveSync(session, pair);
    return null;
  }
  let intent = cloneJson(operation.chromeWriteIntent || {});
  intent.chromeId = String(association.chromeId);
  let found = findChromeNode(root.children || [], association.chromeId);
  if (found) {
    intent.index = found.index;
  }
  await finishChromeWrite(session, pair, operation, intent);
  return String(association.chromeId);
}

async function reconcilePendingCopies (session, pending, chromeRoot) {
  let index = indexChromeSubtree(chromeRoot);
  if (pending.inFlight) {
    reconcileInFlightCopy(pending, index);
  }
  pruneCopyAssociations(pending, index);
  pending.updatedAt = Date.now();
  await persistSyncState(session, pending);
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
    await clearTokenIfCurrent(session);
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
  await assertChromeRootNotReservedByOtherAccount(session, pair.profileUuid, pair.chromeRootId);
  let snapshot = await getCurrentSnapshot(session.token);
  if (!snapshot) {
    await clearTokenIfCurrent(session);
    throw new Error("登录已失效，请重新登录");
  }
  let scopeState = await refreshScopeStates(session.userId, pair.profileUuid,
    buildAppDirectories(snapshot.treeData));
  let current = scopeState.pairs.concat(scopeState.pendings).find(function (item) {
    return item.pairId === pair.pairId;
  });
  if (current && !isPairEligible(current)) {
    pair.manualPaused = Boolean(current.manualPaused);
    pair.missingRootPaused = Boolean(current.missingRootPaused);
    pair.missingRootSide = current.missingRootSide || null;
    pair.missingRootReason = current.missingRootReason || null;
    pair.overlapPaused = Boolean(current.overlapPaused);
    pair.overlapReason = current.overlapReason || null;
    pair.overlapResolved = Boolean(current.overlapResolved);
    throw new Error(pairPauseMessage(current) || "同步目录对已暂停，请恢复后重试");
  }
}

async function refreshScopeStates (userId, profileUuid, appDirectories) {
  let pairs = await getSyncPairs(userId, profileUuid);
  let pendings = await getPendingSyncPairs(userId, profileUuid);
  let chromeTree = await getChromeTree();
  let chromeIndex = indexChromeTree(chromeTree);
  let appById = new Map((Array.isArray(appDirectories) ? appDirectories : []).map(function (item) {
    return [String(item.id), item];
  }));
  let pairIds = new Set(pairs.map(function (item) { return item.pairId; }));
  let visiblePendings = pendings.filter(function (item) { return !pairIds.has(item.pairId); });
  // 已确认解除的旧配对只保留在本地供界面继续替换，不再参与新配对范围校验。
  let scopeEntries = pairs.concat(visiblePendings).filter(function (item) {
    return !item.replacementUnpaired;
  });
  let conflicts = buildScopeConflicts(scopeEntries, chromeIndex, appById);

  async function updateScope (item, storageKey) {
    let before = JSON.stringify(item);
    let chromeNode = chromeIndex.nodes.get(String(item.chromeRootId));
    let appNode = appById.get(String(item.appRootBookmarkId));
    let chromeAvailable = Boolean(chromeNode && typeof chromeNode.url !== "string");
    let appAvailable = Boolean(appNode);
    if (chromeAvailable) {
      item.chromeRootTitle = chromeNode.title || "未命名目录";
    }
    if (appAvailable) {
      item.appRootTitle = appNode.name || "未命名目录";
    }
    if (!chromeAvailable || !appAvailable) {
      item.missingRootPaused = true;
      item.missingRootSide = !chromeAvailable && !appAvailable ? "both"
        : !chromeAvailable ? "chrome" : "app";
      item.missingRootReason = missingRootReason(item.missingRootSide);
    }
    applyScopeStatus(item, conflicts.get(item.pairId) || null);
    if (JSON.stringify(item) !== before) {
      return setVal(storageKey, item);
    }
  }
  await Promise.all(pairs.map(function (item) {
    return updateScope(item, pairKey(userId, item.pairId));
  }).concat(pendings.map(function (item) {
    return updateScope(item, pendingKey(userId, item.pairId));
  })));
  return { pairs, pendings };
}

function missingRootReason (side) {
  if (side === "chrome") {
    return "Chrome 同步目录已缺失，请重新选择目录并完成首次同步";
  }
  if (side === "app") {
    return "签签世界同步目录已缺失，请重新选择目录并完成首次同步";
  }
  return "两端同步目录均已缺失，请重新选择目录并完成首次同步";
}

function pairPauseMessage (pair) {
  if (pair.unpairing) {
    return "正在解除同步目录对，请稍候";
  }
  if (pair.missingRootPaused) {
    return pair.missingRootReason || missingRootReason(pair.missingRootSide || "both");
  }
  if (pair.overlapPaused) {
    return pair.overlapResolved
      ? "同步目录范围重叠已解除，请恢复同步"
      : (pair.overlapReason || "同步目录范围重叠，请先移开重叠目录");
  }
  if (pair.manualPaused) {
    return pair.pauseReason || "同步已暂停，请恢复后继续";
  }
  return "";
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
    item.overlapResolved = false;
    if (item.syncStatus && item.syncStatus !== "overlap") {
      item.statusBeforeOverlap = item.syncStatus;
    }
    item.syncStatus = "overlap";
  } else if (item.overlapPaused || item.syncStatus === "overlap") {
    // 重叠消除后仍保持暂停，等待用户明确恢复；只把可恢复状态持久化。
    item.overlapPaused = true;
    item.overlapResolved = true;
    if (item.syncStatus && item.syncStatus !== "overlap") {
      item.statusBeforeOverlap = item.syncStatus;
    }
    item.syncStatus = "overlap";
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
  let controller = new AbortController();
  let timeout = setTimeout(function () {
    controller.abort();
  }, REQUEST_TIMEOUT_MS);
  try {
    let response;
    try {
      response = await fetch(url, Object.assign({}, options, {
        redirect: "error",
        signal: controller.signal
      }));
    } catch (err) {
      throw createRetryableSyncError("网络连接失败，请检查网络后重试", "network");
    }
    if (!response.ok) {
      let responseMessage = "";
      try {
        let body = await response.json();
        responseMessage = body && body.message ? String(body.message) : "";
      } catch (err) {
        responseMessage = "";
      }
      let retryable = response.status === 408 || response.status === 425 || response.status === 429
        || response.status >= 500;
      let message = responseMessage || ("服务端请求失败（HTTP " + response.status + "）");
      if (retryable) {
        throw createRetryableSyncError(message, "http_" + response.status);
      }
      throw new Error(message);
    }
    let result;
    try {
      result = await response.json();
    } catch (err) {
      if (err && (err.name === "AbortError" || err.name === "TypeError")) {
        throw createRetryableSyncError("读取同步响应时连接中断，请重试", "network");
      }
      throw new Error("服务端响应格式无效");
    }
    if (!result || typeof result.code !== "number") {
      throw new Error("服务端响应格式无效");
    }
    return result;
  } finally {
    clearTimeout(timeout);
  }
}

async function getAccountScopeId (session, profileUuid) {
  return sha256Hex("bookmark-sync-owner\n" + session.userId + "\n" + profileUuid);
}

async function sha256Hex (value) {
  let bytes = new TextEncoder().encode(String(value));
  let digest = await crypto.subtle.digest("SHA-256", bytes);
  return Array.from(new Uint8Array(digest)).map(function (byte) {
    return byte.toString(16).padStart(2, "0");
  }).join("");
}

async function getSessionAccount () {
  let stored = await readSyncSessionStorage();
  if (checkTokenValid(stored.token) && !isSyncSessionId(stored[SYNC_SESSION_KEY])) {
    await getOrCreateSyncSessionId();
    stored = await readSyncSessionStorage();
  }
  let token = stored.token;
  if (!checkTokenValid(token)) {
    return null;
  }
  let payload = getTokenPayload(token);
  let rawUserId = payload && payload.userId;
  let userId = typeof rawUserId === "string" || Number.isInteger(rawUserId) ? String(rawUserId) : "";
  if (!/^\d+$/.test(userId)) {
    return null;
  }
  return { token, userId, sessionId: stored[SYNC_SESSION_KEY] };
}

function readSyncSessionStorage () {
  return new Promise(function (resolve, reject) {
    chrome.storage.local.get(["token", SYNC_SESSION_KEY], function (values) {
      if (chrome.runtime.lastError) {
        reject(new Error(chrome.runtime.lastError.message));
        return;
      }
      resolve(values);
    });
  });
}

async function getOrCreateProfileUuid () {
  let profileUuid = await getVal(SYNC_PROFILE_KEY);
  if (typeof profileUuid === "string" && UUID_PATTERN.test(profileUuid)) {
    return profileUuid;
  }
  return runSerializedTokenMutation(async function () {
    let current = await getVal(SYNC_PROFILE_KEY);
    if (typeof current === "string" && UUID_PATTERN.test(current)) {
      return current;
    }
    let fresh = crypto.randomUUID();
    await setVal(SYNC_PROFILE_KEY, fresh);
    return fresh;
  });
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
  let status = normalizePairStatus(pair);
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
    lastSyncedAt: pair.lastSyncedAt || null,
    lastSyncAttemptAt: pair.lastSyncAttemptAt || null,
    syncStatus: status,
    lastSyncError: pair.lastSyncError ? safeErrorText(pair.lastSyncError) : null,
    retryAt: Number.isFinite(pair.nextRetryAt) ? pair.nextRetryAt : null,
    autoRetry: pair.autoRetry !== false,
    failedItems: sanitizeFailedItems(pair.failedItems),
    canRetry: Boolean(pair.operation) || pair.syncStatus === "retryable"
      || pair.syncStatus === "partial" || status === "partial",
    manualPaused: Boolean(pair.manualPaused),
    pauseReason: pair.pauseReason || null,
    missingRootPaused: Boolean(pair.missingRootPaused),
    missingRootSide: pair.missingRootSide || null,
    missingRootReason: pair.missingRootReason || null,
    overlapPaused: Boolean(pair.overlapPaused),
    overlapReason: pair.overlapReason || null,
    overlapResolved: Boolean(pair.overlapResolved),
    unpairing: Boolean(pair.unpairing),
    unpairPending: Boolean(pair.unpairPending),
    unpairError: pair.unpairError || null,
    replacementPending: Boolean(pair.replacementDraft),
    replacementMode: pair.replacementDraft && pair.replacementDraft.mode || null,
    replacementChromeRootId: pair.replacementDraft && pair.replacementDraft.chromeRootId || null,
    replacementAppRootBookmarkId: pair.replacementDraft && pair.replacementDraft.appRootBookmarkId || null,
    replacementStarted: Boolean(pair.replacementAttempt || pair.replacementUnpaired),
    replacementUnpaired: Boolean(pair.replacementUnpaired),
    replacementError: pair.replacementError || null,
    canPause: !pair.unpairing && !pair.unpairPending && !pair.manualPaused,
    canResume: !pair.unpairing && !pair.unpairPending && !pair.missingRootPaused && !pair.replacementAttempt
      && !pair.replacementUnpaired
      && (Boolean(pair.manualPaused) || Boolean(pair.overlapPaused)),
    canReselect: Boolean(pair.missingRootPaused) && !pair.unpairing,
    canResumeReplacement: Boolean(pair.replacementDraft) && !pair.unpairing
  };
}

function sanitizePending (pending) {
  let status = normalizePairStatus(pending);
  return {
    pairId: pending.pairId,
    chromeRootId: pending.chromeRootId,
    chromeRootTitle: pending.chromeRootTitle,
    appRootBookmarkId: pending.appRootBookmarkId,
    appRootTitle: pending.appRootTitle,
    lastError: pending.lastError || null,
    firstSyncMode: pending.firstSyncMode || null,
    updatedAt: pending.updatedAt,
    syncStatus: status,
    manualPaused: Boolean(pending.manualPaused),
    pauseReason: pending.pauseReason || null,
    missingRootPaused: Boolean(pending.missingRootPaused),
    missingRootSide: pending.missingRootSide || null,
    missingRootReason: pending.missingRootReason || null,
    overlapPaused: Boolean(pending.overlapPaused),
    overlapReason: pending.overlapReason || null,
    overlapResolved: Boolean(pending.overlapResolved),
    unpairing: Boolean(pending.unpairing),
    unpairPending: Boolean(pending.unpairPending),
    unpairError: pending.unpairError || null,
    replacementPairId: pending.replacementPairId || null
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
  if (!current || current.userId !== session.userId || current.token !== session.token
      || current.sessionId !== session.sessionId) {
    throw new Error("登录账号已变化，已停止写入 Chrome 书签，请重新开始同步");
  }
}

async function clearSession () {
  await clearVal("token");
  await setVal(SYNC_SESSION_KEY, crypto.randomUUID());
  await clearSyncAlarm();
}

// 即使没有配对和同步权限，已打开的界面也要在到期时清除私人数据。
// worker 可能休眠。唤醒后重新读取并串行处理，防止旧会话闹钟清除新登录。
function scheduleSessionExpiry () {
  runSerializedTokenMutation(async function () {
    let stored = await readSyncSessionStorage();
    if (!stored.token) {
      await chrome.alarms.clear(SESSION_EXPIRY_ALARM);
    } else if (!checkTokenValid(stored.token)) {
      await clearSession();
    } else {
      await chrome.alarms.create(SESSION_EXPIRY_ALARM, { when: getTokenPayload(stored.token).exp * 1000 });
    }
  }).catch(function () {
    // 会话操作仍逐次校验有效期。
  });
}

function clearTokenIfCurrent (session) {
  return runSerializedTokenMutation(async function () {
    let stored = await readSyncSessionStorage();
    if (stored.token !== session.token || stored[SYNC_SESSION_KEY] !== session.sessionId) {
      return false;
    }
    await clearSession();
    return true;
  });
}

async function createChromeBookmark (session, parentId, node) {
  await assertActiveSession(session);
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
        let detail = chrome.runtime.lastError && chrome.runtime.lastError.message
          ? chrome.runtime.lastError.message : "";
        let err = new Error("写入 Chrome 书签失败：" + details.title + (detail ? "（" + detail + "）" : ""));
        err.permanentItemFailure = isPermanentChromeItemError(detail);
        reject(err);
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

function isTrustedSidePanelSender (sender) {
  if (!sender || sender.id !== chrome.runtime.id || sender.tab || typeof sender.url !== "string") {
    return false;
  }
  return sender.url.split("#")[0].split("?")[0] === chrome.runtime.getURL("side-panel/index.html");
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
function setVals (values) {
  return new Promise((resolve, reject) => {
    chrome.storage.local.set(values, function () {
      if (chrome.runtime.lastError) {
        reject(new Error(chrome.runtime.lastError.message));
        return;
      }
      resolve();
    })
  })
}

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

chrome.alarms.onAlarm.addListener(function (alarm) {
  if (alarm.name === SESSION_EXPIRY_ALARM) {
    scheduleSessionExpiry();
  }
});
chrome.storage.onChanged.addListener(function (changes, area) {
  if (area === "local" && changes.token) {
    scheduleSessionExpiry();
  }
});
scheduleSessionExpiry();
initializeSyncScheduling();
