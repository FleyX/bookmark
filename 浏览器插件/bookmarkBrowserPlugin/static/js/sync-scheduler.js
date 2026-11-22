// Chrome 书签同步的定时调度、状态和重试边界。
var SYNC_ALARM_NAME = "bookmarkSyncPeriodic";
var SYNC_ALARM_PERIOD_MINUTES = 0.5;
var BOOKMARK_EVENT_DEBOUNCE_MS = 1200;
var SYNC_RETRY_DELAYS = [15000, 30000, 60000, 120000, 300000];
var SYNC_STATUSES = ["running", "ready", "overlap", "partial", "retryable"];

var automaticSyncTimer = null;
var automaticSyncQueued = false;
var automaticSyncQueuedReason = "auto";
var automaticSyncQueuedSession = null;
var automaticSyncRunning = false;
var bookmarkListenersAttached = false;

function initializeSyncScheduling () {
  chrome.alarms.onAlarm.addListener(handleSyncAlarm);
  chrome.runtime.onStartup.addListener(handleBrowserStartup);
  chrome.permissions.onAdded.addListener(handleBookmarksPermissionAdded);
  chrome.permissions.onRemoved.addListener(handleBookmarksPermissionRemoved);
  attachBookmarkSyncListeners();
  runSerializedSyncTask(recoverInterruptedPairStatuses)
    .then(async function () {
      if (await hasBookmarksPermission()) {
        attachBookmarkSyncListeners();
      }
      await ensureSyncAlarm();
    })
    .catch(function () {
      // 后台初始化失败时不阻塞右键收藏等既有功能，下一次事件仍会重试。
    });
}

function handleSyncAlarm (alarm) {
  if (alarm && alarm.name === SYNC_ALARM_NAME) {
    // 闹钟事件结束后 worker 可能立即休眠，直接启动异步链，不能等待零延迟计时器。
    runAutomaticSync();
  }
}

function handleBrowserStartup () {
  runSerializedSyncTask(recoverInterruptedPairStatuses)
    .then(async function () {
      if (await hasBookmarksPermission()) {
        attachBookmarkSyncListeners();
      }
      await ensureSyncAlarm();
      scheduleAutomaticSync(0, "session-resume");
    })
    .catch(function () {
      // 定时闹钟仍是失败后的兜底触发点。
    });
}

function handleBookmarksPermissionAdded (permissions) {
  if (!permissions.permissions || !permissions.permissions.includes("bookmarks")) {
    return;
  }
  attachBookmarkSyncListeners();
  ensureSyncAlarm().then(function () {
    scheduleAutomaticSync(0, "session-resume");
  }).catch(function () {});
}

function handleBookmarksPermissionRemoved (permissions) {
  if (!permissions.permissions || !permissions.permissions.includes("bookmarks")) {
    return;
  }
  detachBookmarkSyncListeners();
  clearSyncAlarm().catch(function () {});
}

function attachBookmarkSyncListeners () {
  if (bookmarkListenersAttached || !chrome.bookmarks || !chrome.bookmarks.onCreated) {
    return;
  }
  chrome.bookmarks.onCreated.addListener(handleBookmarkTreeEvent);
  chrome.bookmarks.onRemoved.addListener(handleBookmarkTreeEvent);
  chrome.bookmarks.onChanged.addListener(handleBookmarkTreeEvent);
  chrome.bookmarks.onMoved.addListener(handleBookmarkTreeEvent);
  chrome.bookmarks.onChildrenReordered.addListener(handleBookmarkTreeEvent);
  if (chrome.bookmarks.onImportEnded) {
    chrome.bookmarks.onImportEnded.addListener(handleBookmarkTreeEvent);
  }
  bookmarkListenersAttached = true;
}

function detachBookmarkSyncListeners () {
  if (!bookmarkListenersAttached || !chrome.bookmarks) {
    bookmarkListenersAttached = false;
    return;
  }
  chrome.bookmarks.onCreated.removeListener(handleBookmarkTreeEvent);
  chrome.bookmarks.onRemoved.removeListener(handleBookmarkTreeEvent);
  chrome.bookmarks.onChanged.removeListener(handleBookmarkTreeEvent);
  chrome.bookmarks.onMoved.removeListener(handleBookmarkTreeEvent);
  chrome.bookmarks.onChildrenReordered.removeListener(handleBookmarkTreeEvent);
  if (chrome.bookmarks.onImportEnded) {
    chrome.bookmarks.onImportEnded.removeListener(handleBookmarkTreeEvent);
  }
  bookmarkListenersAttached = false;
}

function handleBookmarkTreeEvent () {
  // 扩展自身的写入也会触发这里；短延迟只合并为一轮，下一轮由基线判定为空操作。
  scheduleAutomaticSync(BOOKMARK_EVENT_DEBOUNCE_MS);
}

function scheduleAutomaticSync (delayMilliseconds, reason, capturedSession) {
  let delay = Math.max(0, Number(delayMilliseconds) || 0);
  let syncReason = reason || "auto";
  // 触发点先绑定会话；延迟计时或排队等待期间切换账号时不再改跑新账号。
  let sessionPromise = capturedSession === undefined ? getSessionAccount() : Promise.resolve(capturedSession);
  if (delay === 0) {
    if (automaticSyncTimer !== null) {
      clearTimeout(automaticSyncTimer);
      automaticSyncTimer = null;
    }
    runAutomaticSync(syncReason, sessionPromise);
    return;
  }
  if (automaticSyncTimer !== null) {
    clearTimeout(automaticSyncTimer);
  }
  automaticSyncTimer = setTimeout(function () {
    automaticSyncTimer = null;
    runAutomaticSync(syncReason, sessionPromise);
  }, delay);
}

async function runAutomaticSync (reason, capturedSession) {
  let syncReason = reason || "auto";
  let sessionPromise = capturedSession || getSessionAccount();
  if (automaticSyncRunning) {
    // 自动触发只保留一个待执行标记，不堆积无限重复任务。
    automaticSyncQueued = true;
    automaticSyncQueuedSession = sessionPromise;
    if (syncReason === "session-resume") {
      automaticSyncQueuedReason = syncReason;
    }
    return;
  }
  automaticSyncRunning = true;
  try {
    let session = await sessionPromise;
    if (!session) {
      return;
    }
    await runSerializedSyncTask(function () {
      return syncEligiblePairs(false, syncReason, session);
    });
  } catch (err) {
    // 单对失败已在配对状态中持久化，自动循环继续等待下一次闹钟。
  } finally {
    automaticSyncRunning = false;
    if (automaticSyncQueued) {
      automaticSyncQueued = false;
      let queuedReason = automaticSyncQueuedReason;
      let queuedSession = automaticSyncQueuedSession;
      automaticSyncQueuedReason = "auto";
      automaticSyncQueuedSession = null;
      scheduleAutomaticSync(250, queuedReason, queuedSession);
    }
  }
}

async function ensureSyncAlarm (expectedSession) {
  let session = await getSessionAccount();
  if (expectedSession && (!session || session.token !== expectedSession.token
      || session.sessionId !== expectedSession.sessionId)) {
    return false;
  }
  let shouldSchedule = false;
  if (session && await hasBookmarksPermission()) {
    let profileUuid = await getOrCreateProfileUuid();
    let pairs = await getSyncPairs(session.userId, profileUuid);
    shouldSchedule = pairs.some(isPairEligible);
  }
  return runSerializedTokenMutation(async function () {
    let stored = await readSyncSessionStorage();
    if (session ? stored.token !== session.token || stored[SYNC_SESSION_KEY] !== session.sessionId
      : checkTokenValid(stored.token)) {
      return false;
    }
    if (!shouldSchedule) {
      await clearSyncAlarm();
      return false;
    }
    if (!await getSyncAlarm()) {
      await createSyncAlarm();
    }
    return true;
  });
}

function getSyncAlarm () {
  return new Promise(function (resolve) {
    chrome.alarms.get(SYNC_ALARM_NAME, function (alarm) {
      void chrome.runtime.lastError;
      resolve(alarm || null);
    });
  });
}

function createSyncAlarm () {
  return new Promise(function (resolve, reject) {
    chrome.alarms.create(SYNC_ALARM_NAME, {
      delayInMinutes: SYNC_ALARM_PERIOD_MINUTES,
      periodInMinutes: SYNC_ALARM_PERIOD_MINUTES
    }, function () {
      if (chrome.runtime.lastError) {
        reject(new Error(chrome.runtime.lastError.message));
        return;
      }
      resolve();
    });
  });
}

function clearSyncAlarm () {
  return new Promise(function (resolve) {
    chrome.alarms.clear(SYNC_ALARM_NAME, function () {
      void chrome.runtime.lastError;
      resolve();
    });
  });
}

async function recoverInterruptedPairStatuses () {
  let all = await getAllLocalStorage();
  let updates = {};
  Object.keys(all).forEach(function (key) {
    if (!key.startsWith(SYNC_PAIR_PREFIX) && !key.startsWith(SYNC_PENDING_PREFIX)) {
      return;
    }
    let pair = all[key];
    if (pair && pair.unpairing) {
      updates[key] = Object.assign({}, pair, {
        unpairing: false,
        unpairPending: true,
        manualPaused: true,
        pauseReason: "解除未确认，请重试",
        unpairError: "上次解除配对在完成前中断",
        updatedAt: Date.now()
      });
    } else if (key.startsWith(SYNC_PAIR_PREFIX) && pair && pair.syncStatus === "running") {
      updates[key] = Object.assign({}, pair, {
        syncStatus: "retryable",
        lastSyncError: pair.lastSyncError || "上次同步在完成前中断，等待自动重试",
        lastSyncAttemptAt: pair.lastSyncAttemptAt || Date.now(),
        autoRetry: true,
        nextRetryAt: Date.now(),
        updatedAt: Date.now()
      });
    }
  });
  let keys = Object.keys(updates);
  if (keys.length === 0) {
    return;
  }
  await new Promise(function (resolve, reject) {
    chrome.storage.local.set(updates, function () {
      if (chrome.runtime.lastError) {
        reject(new Error(chrome.runtime.lastError.message));
        return;
      }
      resolve();
    });
  });
}

function isPairEligible (pair) {
  return Boolean(pair && typeof pair === "object" && !pair.unpairing && !pair.unpairPending
    && !pair.replacementAttempt && !pair.replacementUnpaired
    && !pair.manualPaused && !pair.missingRootPaused && !pair.overlapPaused
    && pair.syncStatus !== "overlap");
}

function shouldPairAutoRun (pair, now) {
  if (!isPairEligible(pair)) {
    return false;
  }
  if (pair.syncStatus === "retryable") {
    if (pair.autoRetry === false) {
      return false;
    }
    if (Number.isFinite(pair.nextRetryAt) && pair.nextRetryAt > now) {
      return false;
    }
  }
  return true;
}

function normalizePairStatus (pair) {
  let status = pair && pair.syncStatus;
  if (pair && pair.unpairing) {
    return "unpairing";
  }
  if (pair && pair.missingRootPaused) {
    return "missing";
  }
  if (pair && pair.overlapPaused) {
    return "overlap";
  }
  if (pair && pair.manualPaused) {
    return "paused";
  }
  if (SYNC_STATUSES.indexOf(status) >= 0) {
    return status;
  }
  return pair && pair.lastSyncError ? "retryable" : "ready";
}

async function markPairRunning (session, pair) {
  let now = Date.now();
  pair.syncStatus = "running";
  pair.lastSyncAttemptAt = now;
  pair.nextRetryAt = null;
  pair.autoRetry = true;
  pair.updatedAt = now;
  await persistPairStatus(session, pair);
}

async function markPairNoOpComplete (session, pair) {
  let now = Date.now();
  let failures = Array.isArray(pair.failedItems) ? pair.failedItems : [];
  let nextStatus = failures.length > 0 ? "partial" : "ready";
  let recovered = pair.syncStatus === "retryable" || pair.syncStatus === "running";
  let changed = pair.syncStatus !== nextStatus || pair.lastSyncError
    || pair.nextRetryAt != null || pair.autoRetry === false;
  pair.syncStatus = nextStatus;
  pair.lastSyncError = null;
  pair.nextRetryAt = null;
  pair.autoRetry = true;
  pair.retryCount = 0;
  pair.lastSyncAttemptAt = now;
  if (recovered && failures.length === 0) {
    pair.lastSyncedAt = now;
  }
  if (changed || recovered) {
    pair.updatedAt = now;
    await persistPairStatus(session, pair);
  }
}

async function markPairFailure (session, pair, err) {
  let now = Date.now();
  let retryable = Boolean(err && err.retryable);
  let attempt = retryable ? Math.min(Number(pair.retryCount || 0) + 1, SYNC_RETRY_DELAYS.length) : 0;
  pair.syncStatus = "retryable";
  pair.lastSyncError = safeErrorText(err);
  pair.lastSyncAttemptAt = now;
  pair.retryCount = attempt;
  pair.autoRetry = retryable;
  pair.nextRetryAt = retryable ? now + SYNC_RETRY_DELAYS[Math.max(0, attempt - 1)] : null;
  pair.updatedAt = now;
  await persistPairStatus(session, pair);
}

async function persistPairStatus (session, pair) {
  if (!pair || !UUID_PATTERN.test(String(pair.pairId || ""))) {
    return;
  }
  await setVal(pairKey(session.userId, pair.pairId), pair);
  notifySyncStateChanged(pair.pairId);
}

function notifySyncStateChanged (pairId) {
  chrome.runtime.sendMessage({
    code: "syncStateChanged",
    receiver: "options",
    data: { pairId: pairId || null }
  }, function () {
    void chrome.runtime.lastError;
  });
}

function createRetryableSyncError (message, code) {
  let err = new Error(message || "网络请求失败，请稍后重试");
  err.retryable = true;
  err.code = code || "temporary";
  return err;
}

function safeErrorText (err) {
  let message = typeof err === "string" ? err : err && err.message ? String(err.message) : "同步失败，请重试";
  return shortenText(message, 240);
}

function sanitizeFailedItems (items) {
  return (Array.isArray(items) ? items : []).map(function (item) {
    return {
      id: typeof item.id === "string" ? item.id : "",
      side: item.side === "app" ? "app" : "chrome",
      appId: Number.isInteger(item.appId) ? item.appId : null,
      chromeId: typeof item.chromeId === "string" ? item.chromeId : null,
      title: shortenText(item.title || "未命名条目", 120),
      reason: shortenText(item.reason || "无法同步该条目", 240),
      code: typeof item.code === "string" ? item.code : "item",
      fingerprint: typeof item.fingerprint === "string" ? item.fingerprint : ""
    };
  });
}

function shortenText (value, maximumLength) {
  let text = String(value == null ? "" : value);
  if (text.length <= maximumLength) {
    return text;
  }
  return text.slice(0, Math.max(0, maximumLength - 1)) + "…";
}
