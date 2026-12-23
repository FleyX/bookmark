var refreshButton = document.getElementById("refresh");
var syncAllButton = document.getElementById("syncAll");
var statusElement = document.getElementById("status");
var loginPanel = document.getElementById("loginPanel");
var loginButton = document.getElementById("login");
var permissionPanel = document.getElementById("permissionPanel");
var permissionButton = document.getElementById("permission");
var setupPanel = document.getElementById("setupPanel");
var setupForm = document.getElementById("setupForm");
var chromeDirectorySelect = document.getElementById("chromeDirectory");
var appDirectorySelect = document.getElementById("appDirectory");
var startButton = document.getElementById("start");
var pairsPanel = document.getElementById("pairsPanel");
var pairList = document.getElementById("pairList");
var pairCount = document.getElementById("pairCount");
var setupMode = document.getElementById("setupMode");
var replacementNotice = document.getElementById("replacementNotice");
var replacementNoticeText = document.getElementById("replacementNoticeText");
var cancelReplacementSelectionButton = document.getElementById("cancelReplacementSelection");
var previewPanel = document.getElementById("previewPanel");
var previewTitle = document.getElementById("previewTitle");
var previewDirection = document.getElementById("previewDirection");
var previewSummary = document.getElementById("previewSummary");
var previewDeletedCount = document.getElementById("previewDeletedCount");
var previewSource = document.getElementById("previewSource");
var previewDestination = document.getElementById("previewDestination");
var previewImpact = document.getElementById("previewImpact");
var previewFingerprint = document.getElementById("previewFingerprint");
var cancelPreviewButton = document.getElementById("cancelPreview");
var confirmPreviewButton = document.getElementById("confirmPreview");

var busy = false;
var loginWindowId = null;
var setupAvailable = false;
var hasSyncPairs = false;
var pairRefreshTimer = null;
var currentPreview = null;
var currentPairs = [];
var currentPendings = [];
var replacementPairId = null;
var currentSessionId = null;
var stateRequestSerial = 0;
var sessionRefreshQueued = false;

refreshButton.addEventListener("click", refreshState);
syncAllButton.addEventListener("click", syncAllNow);
loginButton.addEventListener("click", openLoginWindow);
permissionButton.addEventListener("click", requestBookmarksPermission);
setupForm.addEventListener("submit", startSyncPair);
setupForm.addEventListener("change", handleSetupModeChange);
pairList.addEventListener("click", handlePairAction);
cancelPreviewButton.addEventListener("click", cancelPreview);
confirmPreviewButton.addEventListener("click", confirmPreview);
cancelReplacementSelectionButton.addEventListener("click", cancelReplacementSelection);
chrome.windows.onRemoved.addListener(handleWindowRemoved);
chrome.runtime.onMessage.addListener(handleRuntimeMessage);
chrome.storage.onChanged.addListener(handleStorageChange);
if (chrome.permissions.onAdded) {
  chrome.permissions.onAdded.addListener(function () {
    refreshState();
  });
  chrome.permissions.onRemoved.addListener(function () {
    refreshState();
  });
}

init();

async function init () {
  handleSetupModeChange();
  await refreshState();
}

async function refreshState () {
  if (busy) {
    sessionRefreshQueued = true;
    return;
  }
  let requestId = ++stateRequestSerial;
  setBusy(true);
  showStatus("正在读取同步状态...", "");
  try {
    let state = await readState();
    if (requestId !== stateRequestSerial) {
      return;
    }
    await renderState(state);
  } catch (err) {
    if (requestId !== stateRequestSerial) {
      return;
    }
    showLoginOnly(false);
    showStatus(err.message || "读取同步状态失败，请重试", "error");
  } finally {
    setBusy(false);
    if (sessionRefreshQueued) {
      sessionRefreshQueued = false;
      window.setTimeout(refreshState, 0);
    }
  }
}

async function readState () {
  let state = await sendToBackground("getSyncState", null);
  if (!state || !state.ok) {
    throw new Error(state && state.message ? state.message : "读取同步状态失败");
  }
  return state;
}

async function renderState (state) {
  if (state && state.sessionId) {
    currentSessionId = state.sessionId;
  }
  if (!state.authenticated) {
    showLoginOnly(true);
    showStatus("请先登录签签世界后再设置同步。", "");
    return;
  }

  if (!state.bookmarksPermission) {
    showPermissionOnly();
    showStatus("尚未获得 Chrome 书签访问权限。", "");
    return;
  }

  let chromeDirectories = await getChromeDirectories();
  showMainPanels(state.appDirectories || [], chromeDirectories, state.pairs || [], state.pendings || []);
}

function showLoginOnly (show) {
  if (show) {
    invalidateSessionSelections();
    currentPairs = [];
    currentPendings = [];
  }
  syncAllButton.disabled = true;
  loginPanel.hidden = !show;
  permissionPanel.hidden = true;
  setupPanel.hidden = true;
  pairsPanel.hidden = true;
  previewPanel.hidden = true;
}

function showPermissionOnly () {
  invalidateSessionSelections();
  currentPairs = [];
  currentPendings = [];
  syncAllButton.disabled = true;
  loginPanel.hidden = true;
  permissionPanel.hidden = false;
  setupPanel.hidden = true;
  pairsPanel.hidden = true;
  previewPanel.hidden = true;
}

function showMainPanels (appDirectories, chromeDirectories, pairs, pendings) {
  loginPanel.hidden = true;
  permissionPanel.hidden = true;
  setupPanel.hidden = false;
  pairsPanel.hidden = false;
  renderDirectoryOptions(chromeDirectorySelect, chromeDirectories);
  renderDirectoryOptions(appDirectorySelect, appDirectories);
  if (currentPreview && !matchesPreviewSelection()) {
    cancelPreview();
  }
  renderSavedPairs(pairs, pendings);
  syncAllButton.disabled = busy || pairs.length === 0;

  let noDirectories = appDirectories.length === 0 || chromeDirectories.length === 0;
  setupAvailable = !noDirectories;
  setupForm.hidden = noDirectories;
  startButton.disabled = busy || noDirectories;
  if (noDirectories) {
    showStatus(appDirectories.length === 0 ? "签签世界没有可选择的书签目录。" : "Chrome 没有可写的书签目录。", "error");
  } else {
    showStatus("", "");
  }
}

function renderSavedPairs (pairs, pendings) {
  currentPairs = Array.isArray(pairs) ? pairs : [];
  currentPendings = Array.isArray(pendings) ? pendings : [];
  pairList.textContent = "";
  hasSyncPairs = pairs.length > 0;
  pairCount.textContent = String(pairs.length + pendings.length) + " 对";
  if (pairs.length === 0 && pendings.length === 0) {
    let empty = document.createElement("p");
    empty.className = "empty";
    empty.textContent = "尚未建立同步目录对。";
    pairList.appendChild(empty);
    return;
  }
  pendings.forEach(function (pending) {
    pairList.appendChild(renderPendingCard(pending));
  });
  pairs.forEach(function (pair) {
    pairList.appendChild(renderPairCard(pair));
  });
}

function renderPairCard (pair) {
  let card = document.createElement("article");
  card.className = "pairCard";

  let titleRow = document.createElement("div");
  titleRow.className = "cardTitle";
  let title = document.createElement("h3");
  title.textContent = (pair.chromeRootTitle || pair.chromeRootId) + " ↔ " + (pair.appRootTitle || pair.appRootBookmarkId);
  let status = normalizeStatus(pair);
  let badge = document.createElement("span");
  badge.className = "statusBadge " + status;
  badge.textContent = pairStatusLabel(pair, status);
  titleRow.appendChild(title);
  titleRow.appendChild(badge);
  card.appendChild(titleRow);

  card.appendChild(renderPairMeta(pair));
  let summary = document.createElement("p");
  summary.className = "hint";
  summary.textContent = "已保存稳定对应关系 " + pair.itemCount + " 条，应用侧投影共 " + countNodes(pair.tree) + " 个节点。";
  card.appendChild(summary);

  let actions = document.createElement("div");
  actions.className = "syncActions";
  if (status === "ready" || status === "running" || status === "retryable" || status === "partial") {
    let syncButton = createPairButton(status === "retryable" || status === "partial" ? "重试同步" : "立即同步",
      "sync", pair.pairId);
    syncButton.className = "ext-btn ext-btn--primary";
    syncButton.disabled = busy;
    actions.appendChild(syncButton);
  }
  if (pair.canResume) {
    let resumeButton = createPairButton("恢复同步", "resume", pair.pairId);
    resumeButton.className = "ext-btn ext-btn--primary";
    resumeButton.disabled = busy || pair.unpairing;
    actions.appendChild(resumeButton);
  }
  if (pair.replacementPending && pair.canResumeReplacement) {
    let continueButton = createPairButton("继续替换", "resumeReplacement", pair.pairId);
    continueButton.className = "ext-btn ext-btn--primary";
    continueButton.disabled = busy || pair.unpairing;
    actions.appendChild(continueButton);
  }
  if (pair.canReselect) {
    let reselectButton = createPairButton("重新选择目录", "reselect", pair.pairId);
    reselectButton.className = pair.replacementPending ? "ext-btn ext-btn--secondary" : "ext-btn ext-btn--primary";
    reselectButton.disabled = busy || pair.unpairing;
    actions.appendChild(reselectButton);
  }
  if (pair.canPause && status !== "unpairing") {
    let pauseButton = createPairButton("暂停同步", "pause", pair.pairId);
    pauseButton.className = "ext-btn ext-btn--secondary";
    pauseButton.disabled = busy || pair.unpairing;
    actions.appendChild(pauseButton);
  }
  let unpairButton = createPairButton(pair.unpairPending ? "重试解除配对" : "解除配对", "unpair", pair.pairId);
  unpairButton.className = "ext-btn ext-btn--danger";
  unpairButton.disabled = busy || pair.unpairing;
  actions.appendChild(unpairButton);

  let syncStatus = document.createElement("p");
  syncStatus.className = "syncStatus" + (status === "overlap" || status === "retryable"
    || status === "missing" || status === "unpairing" ? " error" : "");
  syncStatus.textContent = syncStatusText(pair, status);
  actions.appendChild(syncStatus);
  card.appendChild(actions);

  let success = document.createElement("p");
  success.className = "lastSuccess";
  success.textContent = pair.lastSyncedAt
    ? "最近一次成功同步：" + formatTime(pair.lastSyncedAt)
    : "尚无成功同步记录。";
  card.appendChild(success);

  if (Array.isArray(pair.failedItems) && pair.failedItems.length > 0) {
    card.appendChild(renderFailedItems(pair.failedItems));
  }

  let details = document.createElement("details");
  let detailsSummary = document.createElement("summary");
  detailsSummary.textContent = "查看应用侧同步结果";
  details.appendChild(detailsSummary);
  let tree = document.createElement("div");
  tree.className = "tree";
  renderPairTree(tree, pair.tree || []);
  details.appendChild(tree);
  card.appendChild(details);
  return card;
}

function normalizeStatus (pair) {
  if (pair.unpairing) {
    return "unpairing";
  }
  if (pair.missingRootPaused) {
    return "missing";
  }
  if (pair.overlapPaused) {
    return "overlap";
  }
  if (pair.manualPaused) {
    return "paused";
  }
  let statuses = ["running", "ready", "overlap", "partial", "retryable"];
  return statuses.indexOf(pair.syncStatus) >= 0
    ? pair.syncStatus
    : pair.lastSyncError ? "retryable" : "ready";
}

function pairStatusLabel (pair, status) {
  if (status === "running") {
    return "同步中";
  }
  if (status === "unpairing") {
    return "正在解除";
  }
  if (status === "missing") {
    return "目录缺失已暂停";
  }
  if (status === "overlap") {
    return pair.overlapResolved ? "重叠已解除，待恢复" : "范围重叠已暂停";
  }
  if (status === "paused") {
    return "已暂停";
  }
  if (status === "partial") {
    return "部分同步 " + (Array.isArray(pair.failedItems) ? pair.failedItems.length : 0) + " 项";
  }
  if (status === "retryable") {
    return pair.autoRetry === false ? "同步失败" : "等待自动重试";
  }
  return "已同步";
}

function syncStatusText (pair, status) {
  if (status === "unpairing") {
    return "正在向服务端确认解除配对，完成前不会继续同步。";
  }
  if (pair.unpairPending && pair.unpairError) {
    return "解除结果未确认：" + pair.unpairError + "；请点击“重试解除配对”。";
  }
  if (status === "missing") {
    return pair.missingRootReason || "同步目录已缺失，请重新选择目录并完成首次同步。";
  }
  if (status === "overlap") {
    return pair.overlapResolved
      ? "目录范围重叠已解除，目录对仍保持暂停；点击“恢复同步”即可继续。"
      : (pair.overlapReason || "同步目录范围重叠，请先移开重叠目录。");
  }
  if (status === "paused") {
    if (pair.replacementPending) {
      return (pair.replacementError || "目录替换尚未完成") + "；请继续替换后恢复同步。";
    }
    return pair.pauseReason || "用户已暂停同步；两端内容仍可编辑，恢复后会补同步。";
  }
  if (status === "retryable" && pair.lastSyncError) {
    if (pair.retryAt) {
      return pair.lastSyncError + "；预计 " + formatTime(pair.retryAt) + " 自动重试";
    }
    return pair.lastSyncError;
  }
  if (status === "partial") {
    return "部分条目无法同步，其他条目已处理；修正失败项后点击重试同步。";
  }
  if (status === "running") {
    return "正在处理当前目录对...";
  }
  return pair.lastSyncedAt ? "当前目录对已同步。" : "等待首次日常同步。";
}

function renderFailedItems (items) {
  let section = document.createElement("section");
  section.className = "failureList";
  let title = document.createElement("h4");
  title.textContent = "未同步条目";
  section.appendChild(title);
  items.forEach(function (item) {
    let row = document.createElement("div");
    row.className = "failureItem";
    let name = document.createElement("strong");
    name.textContent = (item.side === "app" ? "签签世界：" : "Chrome：") + (item.title || "未命名条目");
    let reason = document.createElement("span");
    reason.textContent = item.reason || "无法同步该条目";
    row.appendChild(name);
    row.appendChild(reason);
    section.appendChild(row);
  });
  return section;
}

function renderPendingCard (pending) {
  let card = document.createElement("article");
  card.className = "pairCard pendingCard";
  let titleRow = document.createElement("div");
  titleRow.className = "cardTitle";
  let title = document.createElement("h3");
  title.textContent = (pending.chromeRootTitle || pending.chromeRootId) + " ↔ " + (pending.appRootTitle || pending.appRootBookmarkId);
  let status = normalizeStatus(pending);
  let badge = document.createElement("span");
  let incomplete = status === "ready" || status === "retryable" || status === "running";
  badge.className = "statusBadge " + (incomplete ? "retryable" : status);
  badge.textContent = incomplete ? "首次同步未完成" : pairStatusLabel(pending, status);
  titleRow.appendChild(title);
  titleRow.appendChild(badge);
  card.appendChild(titleRow);
  card.appendChild(renderPairMeta(pending));

  let message = document.createElement("p");
  let blocked = pending.missingRootPaused || pending.unpairing || pending.manualPaused
    || (pending.overlapPaused && !pending.overlapResolved);
  message.className = blocked || pending.lastError ? "pendingError" : "hint";
  message.textContent = pending.missingRootPaused
    ? (pending.missingRootReason || "同步目录已缺失，请解除后重新选择")
    : pending.unpairing ? "正在确认解除配对，完成前不会继续同步。"
      : pending.overlapPaused ? (pending.overlapResolved
        ? "范围重叠已解除，可以重试该首次同步。"
        : (pending.overlapReason || "同步目录范围重叠，请先移开重叠目录"))
        : pending.lastError || "上次同步在完成前中断，可继续重试。";
  card.appendChild(message);

  let actions = document.createElement("div");
  actions.className = "syncActions";
  let button = createPairButton("重试同步", "retry", pending.pairId);
  button.className = "ext-btn ext-btn--primary";
  button.dataset.paused = String(blocked);
  button.disabled = busy || blocked;
  actions.appendChild(button);
  let unpairButton = createPairButton(pending.unpairPending ? "重试解除配对" : "解除配对", "unpair", pending.pairId);
  unpairButton.className = "ext-btn ext-btn--danger";
  unpairButton.disabled = busy || pending.unpairing;
  actions.appendChild(unpairButton);
  card.appendChild(actions);
  return card;
}

function renderPairMeta (pair) {
  let meta = document.createElement("dl");
  meta.className = "pairMeta";
  appendMetaItem(meta, "Chrome 目录", pair.chromeRootTitle || pair.chromeRootId);
  appendMetaItem(meta, "签签世界目录", pair.appRootTitle || String(pair.appRootBookmarkId));
  return meta;
}

function appendMetaItem (parent, label, value) {
  let item = document.createElement("div");
  let term = document.createElement("dt");
  term.textContent = label;
  let description = document.createElement("dd");
  description.textContent = value;
  item.appendChild(term);
  item.appendChild(description);
  parent.appendChild(item);
}

function createPairButton (text, action, pairId) {
  let button = document.createElement("button");
  button.type = "button";
  button.textContent = text;
  button.dataset.pairAction = action;
  button.dataset.pairId = pairId;
  return button;
}

function handlePairAction (event) {
  let button = event.target.closest("button[data-pair-action]");
  if (!button) {
    return;
  }
  let action = button.dataset.pairAction;
  let pairId = button.dataset.pairId;
  if (action === "retry") {
    void retrySyncPair(pairId);
  } else if (action === "sync") {
    void syncNow(pairId);
  } else if (action === "pause") {
    void pausePair(pairId);
  } else if (action === "resume") {
    void resumePair(pairId);
  } else if (action === "reselect") {
    beginReplacementSelection(pairId);
  } else if (action === "resumeReplacement") {
    void resumeReplacement(pairId);
  } else if (action === "unpair") {
    void unpairPair(pairId);
  }
}

function formatTime (value) {
  let date = new Date(value);
  if (!Number.isFinite(date.getTime())) {
    return "未知时间";
  }
  return date.toLocaleString("zh-CN", { hour12: false });
}

async function syncAllNow () {
  if (busy) {
    return;
  }
  let actionSessionId = captureActionSession();
  setBusy(true);
  showStatus("正在同步当前配置文件的全部目录对...", "");
  try {
    let result = await sendToBackground("syncNow", null);
    await assertActionSession(actionSessionId);
    await refreshStateWithoutBusy();
    if (!result || !result.ok) {
      showStatus(result && result.message ? result.message : "同步失败，请重试", "error");
    } else if (result.partialCount > 0) {
      showStatus(result.message + "，请查看失败项。", "");
    } else {
      showStatus(result.message || "同步完成。", "success");
    }
  } catch (err) {
    try {
      await refreshStateWithoutBusy();
    } catch (refreshError) {
      showLoginOnly(false);
    }
    showStatus(err.message || "同步失败，请重试", "error");
  } finally {
    setBusy(false);
    await finishActionSession();
  }
}

async function syncNow (pairId) {
  if (busy) {
    return;
  }
  let actionSessionId = captureActionSession();
  setBusy(true);
  showStatus("正在同步该目录对，请勿关闭设置页...", "");
  try {
    let result = await sendToBackground("syncNow", { pairId });
    await assertActionSession(actionSessionId);
    await refreshStateWithoutBusy();
    if (!result || !result.ok) {
      showStatus(result && result.message ? result.message : "同步失败，请重试", "error");
    } else if (result.skipped) {
      showStatus(result.message || "该目录对已暂停，未执行同步。", "");
    } else if (result.pair && result.pair.syncStatus === "partial") {
      showStatus("部分条目无法同步，其他条目已处理；请查看失败项。", "");
    } else {
      showStatus("同步完成，两端书签已更新。", "success");
    }
  } catch (err) {
    try {
      await refreshStateWithoutBusy();
    } catch (refreshError) {
      showLoginOnly(false);
    }
    showStatus(err.message || "同步失败，请重试", "error");
  } finally {
    setBusy(false);
    await finishActionSession();
  }
}


function beginReplacementSelection (pairId) {
  let pair = currentPairs.find(function (item) {
    return item.pairId === pairId;
  });
  if (!pair || busy) {
    return;
  }
  replacementPairId = pairId;
  currentPreview = null;
  previewPanel.hidden = true;
  let chromeRootId = pair.replacementChromeRootId || pair.chromeRootId;
  let appRootBookmarkId = pair.replacementAppRootBookmarkId || pair.appRootBookmarkId;
  selectDirectoryValue(chromeDirectorySelect, chromeRootId);
  selectDirectoryValue(appDirectorySelect, appRootBookmarkId);
  let mode = pair.replacementMode || getSelectedSetupMode();
  setSetupMode(mode);
  replacementNoticeText.textContent = "正在为“" + (pair.chromeRootTitle || pair.chromeRootId)
    + " ↔ " + (pair.appRootTitle || pair.appRootBookmarkId)
    + "”重新选择目录。确认覆盖或开始合并前，原目录对和两端内容保持不变。";
  replacementNotice.hidden = false;
  startButton.textContent = "开始目录替换";
  setupPanel.scrollIntoView({ behavior: "smooth", block: "start" });
}

function selectDirectoryValue (select, value) {
  let expected = String(value == null ? "" : value);
  if (Array.from(select.options).some(function (option) { return option.value === expected; })) {
    select.value = expected;
  }
}

function setSetupMode (mode) {
  let input = setupForm.querySelector('input[name="firstSyncMode"][value="' + mode + '"]');
  if (input) {
    input.checked = true;
  }
  handleSetupModeChange();
}

function invalidateSessionSelections () {
  clearReplacementSelection();
  currentPreview = null;
  currentPairs = [];
  currentPendings = [];
  hasSyncPairs = false;
  pairList.textContent = "";
  pairCount.textContent = "0 对";
  syncAllButton.disabled = true;
  previewPanel.hidden = true;
  setupPanel.hidden = true;
  pairsPanel.hidden = true;
  chromeDirectorySelect.textContent = "";
  appDirectorySelect.textContent = "";
  let mergeMode = setupForm.querySelector('input[name="firstSyncMode"][value="MERGE"]');
  if (mergeMode) {
    mergeMode.checked = true;
  }
  handleSetupModeChange();
  setBusy(busy);
}

function clearReplacementSelection () {
  replacementPairId = null;
  replacementNotice.hidden = true;
  replacementNoticeText.textContent = "";
  startButton.textContent = "开始首次同步";
}

async function cancelReplacementDraftIfNeeded () {
  let pairId = replacementPairId;
  if (!pairId) {
    return;
  }
  try {
    let result = await sendToBackground("cancelSyncReplacement", { pairId: pairId });
    if (!result || !result.ok) {
      throw new Error(result && result.message ? result.message : "取消目录替换失败");
    }
  } catch (err) {
    // 替换交接已经开始时不能取消；保留草稿并让用户继续完成或解除。
    showStatus(err.message || "目录替换已经开始，无法取消。", "error");
    throw err;
  }
  clearReplacementSelection();
}

async function cancelReplacementSelection () {
  if (busy) {
    return;
  }
  let actionSessionId = captureActionSession();
  setBusy(true);
  try {
    await cancelReplacementDraftIfNeeded();
    await assertActionSession(actionSessionId);
    clearReplacementSelection();
    currentPreview = null;
    previewPanel.hidden = true;
    await refreshStateWithoutBusy();
    showStatus("已取消目录替换，原目录对和两端内容保持不变。", "");
  } catch (err) {
    showStatus(err.message || "取消目录替换失败，请重试。", "error");
  } finally {
    setBusy(false);
    await finishActionSession();
  }
}

async function pausePair (pairId) {
  if (busy) {
    return;
  }
  let actionSessionId = captureActionSession();
  setBusy(true);
  showStatus("正在暂停该目录对...", "");
  try {
    let result = await sendToBackground("pauseSyncPair", { pairId: pairId });
    await assertActionSession(actionSessionId);
    if (!result || !result.ok) {
      throw new Error(result && result.message ? result.message : "暂停同步失败");
    }
    await refreshStateWithoutBusy();
    showStatus("已暂停同步；配对、对应关系和两端内容均已保留。", "success");
  } catch (err) {
    showStatus(err.message || "暂停同步失败，请重试", "error");
  } finally {
    setBusy(false);
    await finishActionSession();
  }
}

async function resumePair (pairId) {
  if (busy) {
    return;
  }
  let actionSessionId = captureActionSession();
  setBusy(true);
  showStatus("正在检查两端目录并恢复同步...", "");
  try {
    let result = await sendToBackground("resumeSyncPair", { pairId: pairId });
    await assertActionSession(actionSessionId);
    await refreshStateWithoutBusy();
    if (!result || !result.ok) {
      showStatus(result && result.message ? result.message : "恢复同步失败，请重试", "error");
    } else if (result.skipped) {
      showStatus(result.message || "目录对仍未满足恢复条件。", "");
    } else if (result.pair && result.pair.syncStatus === "partial") {
      showStatus("同步已恢复，但部分条目无法同步；请查看失败项。", "");
    } else {
      showStatus("同步已恢复，暂停期间的编辑已补同步。", "success");
    }
  } catch (err) {
    try {
      await refreshStateWithoutBusy();
    } catch (refreshError) {
      showLoginOnly(false);
    }
    showStatus(err.message || "恢复同步失败，请重试", "error");
  } finally {
    setBusy(false);
    await finishActionSession();
  }
}

async function resumeReplacement (pairId) {
  if (busy) {
    return;
  }
  let actionSessionId = captureActionSession();
  replacementPairId = pairId;
  setBusy(true);
  showStatus("正在继续完成目录替换...", "");
  try {
    let result = await sendToBackground("resumeSyncReplacement", { pairId: pairId });
    await assertActionSession(actionSessionId);
    if (result && result.stale && result.preview) {
      showPreview(normalizePreview(result.preview, result.preview.mode || "KEEP_APP"));
      showStatus("目录内容已变化，请重新确认覆盖。", "error");
      return;
    }
    if (!result || !result.ok) {
      throw new Error(result && result.message ? result.message : "继续目录替换失败");
    }
    clearReplacementSelection();
    await refreshStateWithoutBusy();
    showStatus("目录替换已完成，新的目录对已建立。", "success");
  } catch (err) {
    try {
      await refreshStateWithoutBusy();
    } catch (refreshError) {
      showLoginOnly(false);
    }
    showStatus(err.message || "继续目录替换失败，请重试", "error");
  } finally {
    setBusy(false);
    await finishActionSession();
  }
}

async function unpairPair (pairId) {
  if (busy) {
    return;
  }
  let actionSessionId = captureActionSession();
  let pair = currentPairs.concat(currentPendings).find(function (item) {
    return item.pairId === pairId;
  });
  let name = pair
    ? (pair.chromeRootTitle || pair.chromeRootId) + " ↔ " + (pair.appRootTitle || pair.appRootBookmarkId)
    : "该目录对";
  if (!window.confirm("解除“" + name + "”？两端书签目录和内容都会保留，后续修改不再同步。")) {
    return;
  }
  setBusy(true);
  showStatus("正在解除配对并确认服务端结果...", "");
  try {
    let result = await sendToBackground("unpairSyncPair", { pairId: pairId });
    await assertActionSession(actionSessionId);
    if (!result || !result.ok) {
      throw new Error(result && result.message ? result.message : "解除配对失败");
    }
    if (replacementPairId === pairId) {
      clearReplacementSelection();
    }
    await refreshStateWithoutBusy();
    showStatus("已解除配对；两端目录及内容均已保留。", "success");
  } catch (err) {
    try {
      await refreshStateWithoutBusy();
    } catch (refreshError) {
      showLoginOnly(false);
    }
    showStatus(err.message || "解除结果未确认，请重试解除配对", "error");
  } finally {
    setBusy(false);
    await finishActionSession();
  }
}

function renderPairTree (container, nodes) {
  container.textContent = "";
  if (!Array.isArray(nodes) || nodes.length === 0) {
    let empty = document.createElement("p");
    empty.className = "empty";
    empty.textContent = "所选目录当前没有子项。";
    container.appendChild(empty);
    return;
  }
  let root = document.createElement("ul");
  appendTreeNodes(root, nodes);
  container.appendChild(root);
}

function appendTreeNodes (parent, nodes) {
  nodes.forEach(function (node) {
    let item = document.createElement("li");
    let title = document.createElement("span");
    title.textContent = typeof node.title === "string" && node.title ? node.title : "未命名条目";
    if (typeof node.url === "string") {
      item.appendChild(title);
      let url = document.createElement("span");
      url.className = "url";
      url.textContent = node.url;
      item.appendChild(url);
    } else {
      title.className = "folder";
      item.appendChild(title);
      if (Array.isArray(node.children) && node.children.length > 0) {
        let children = document.createElement("ul");
        appendTreeNodes(children, node.children);
        item.appendChild(children);
      }
    }
    parent.appendChild(item);
  });
}

function countNodes (nodes) {
  let count = 0;
  (Array.isArray(nodes) ? nodes : []).forEach(function (node) {
    count += 1;
    count += countNodes(node.children);
  });
  return count;
}

async function requestBookmarksPermission () {
  if (busy) {
    return;
  }
  setBusy(true);
  showStatus("正在请求 Chrome 书签权限...", "");
  try {
    let granted = await requestPermission();
    if (!granted) {
      showStatus("未获得书签权限，无法选择 Chrome 目录。", "error");
      return;
    }
    await refreshStateWithoutBusy();
  } catch (err) {
    showStatus(err.message || "请求权限失败，请重试", "error");
  } finally {
    setBusy(false);
  }
}

async function startSyncPair (event) {
  event.preventDefault();
  let chromeRootId = chromeDirectorySelect.value;
  let appRootBookmarkId = Number(appDirectorySelect.value);
  let mode = getSelectedSetupMode();
  if (!chromeRootId || !Number.isInteger(appRootBookmarkId)) {
    showStatus("请选择完整的同步目录。", "error");
    return;
  }
  let replacePairId = replacementPairId;
  if (mode === "MERGE") {
    await runMergeAction("startSyncPair", { chromeRootId, appRootBookmarkId, mode, replacePairId },
      replacePairId ? "目录替换完成，新的目录对已建立。" : "目录对已建立，首次同步已完成。");
    return;
  }
  await requestOverwritePreview({ chromeRootId, appRootBookmarkId, mode, replacePairId });
}

function handleSetupModeChange () {
  let mode = getSelectedSetupMode();
  setupMode.textContent = mode === "KEEP_APP" ? "保留应用侧"
    : mode === "KEEP_BROWSER" ? "保留浏览器侧" : "全部保留";
  if (currentPreview && !matchesPreviewSelection()) {
    cancelPreview();
  }
}

function matchesPreviewSelection () {
  return getSelectedSetupMode() === currentPreview.mode
    && chromeDirectorySelect.value === currentPreview.chromeRootId
    && Number(appDirectorySelect.value) === currentPreview.appRootBookmarkId;
}

function getSelectedSetupMode () {
  let selected = setupForm.querySelector('input[name="firstSyncMode"]:checked');
  return selected ? selected.value : "MERGE";
}

async function requestOverwritePreview (selection) {
  if (busy) {
    return;
  }
  let actionSessionId = captureActionSession();
  setBusy(true);
  showStatus("正在计算覆盖范围和删除项数，请勿关闭设置页...", "");
  try {
    let result = await sendToBackground("previewFirstSync", selection);
    await assertActionSession(actionSessionId);
    if (!result || !result.ok || !result.preview) {
      throw new Error(result && result.message ? result.message : "覆盖预览失败，请重试");
    }
    showPreview(normalizePreview(result.preview, selection.mode));
    showStatus("预览已生成。确认前不会修改任何书签。", "");
  } catch (err) {
    showStatus(err.message || "覆盖预览失败，请重试", "error");
  } finally {
    setBusy(false);
    await finishActionSession();
  }
}

function normalizePreview (preview, mode) {
  return Object.assign({}, preview, {
    mode: preview.mode || mode || preview.direction,
    operationId: preview.operationId || (currentPreview && currentPreview.operationId) || crypto.randomUUID()
  });
}

function showPreview (preview) {
  // “重试同步”和“继续替换”也可能返回新预览，此时表单可能仍选着别的目录。
  currentPreview = null;
  selectDirectoryValue(chromeDirectorySelect, preview.chromeRootId);
  selectDirectoryValue(appDirectorySelect, preview.appRootBookmarkId);
  setSetupMode(preview.mode);
  currentPreview = preview;
  if (!matchesPreviewSelection()) {
    currentPreview = null;
    previewPanel.hidden = true;
    throw new Error("所选目录已变化，请刷新状态后重新预览。");
  }
  let keepApp = preview.mode === "KEEP_APP";
  previewTitle.textContent = (preview.replacementPairId || replacementPairId ? "目录替换：" : "")
    + (keepApp ? "确认覆盖 Chrome 目录" : "确认覆盖签签世界目录");
  previewDirection.textContent = keepApp ? "保留应用侧" : "保留浏览器侧";
  previewSummary.textContent = keepApp
    ? "将保留签签世界侧内容，把所选 Chrome 目录内现有内容替换为应用侧内容。"
    : "将保留 Chrome 侧内容，把所选签签世界目录内现有内容替换为浏览器侧内容。";
  previewDeletedCount.textContent = String(preview.deletedCount || 0) + " 项（含目录及其子项）";
  previewSource.textContent = keepApp ? preview.appRootTitle : preview.chromeRootTitle;
  previewDestination.textContent = keepApp ? preview.chromeRootTitle : preview.appRootTitle;
  let affected = Array.from(new Set((preview.affectedProfiles || []).map(function (item) {
    return item.profileUuid;
  })));
  if (!keepApp) {
    previewImpact.hidden = false;
    previewImpact.textContent = affected.length > 0
      ? "该覆盖会影响另外 " + affected.length + " 个同步范围重叠的 Chrome 配置文件。它们下次同步时会收到这些变更。"
      : "覆盖后的变更也会同步到与该目录配对的其他浏览器。";
  } else {
    previewImpact.hidden = true;
    previewImpact.textContent = "";
  }
  previewFingerprint.textContent = preview.fingerprint || "";
  previewPanel.hidden = false;
  confirmPreviewButton.disabled = busy;
  cancelPreviewButton.disabled = busy;
  previewTitle.focus();
}

function cancelPreview () {
  let restoreFocus = previewPanel.contains(document.activeElement);
  currentPreview = null;
  previewPanel.hidden = true;
  if (restoreFocus) {
    let focusTarget = !setupForm.hidden && !setupPanel.hidden && !startButton.disabled ? startButton : refreshButton;
    focusTarget.focus();
  }
  void cancelReplacementDraftIfNeeded().catch(function () {});
  showStatus("已取消覆盖，两端原有内容保持不变。", "");
}

async function confirmPreview () {
  if (busy || !currentPreview) {
    return;
  }
  let actionSessionId = captureActionSession();
  if (!matchesPreviewSelection()) {
    cancelPreview();
    showStatus("所选目录已变化，请重新预览。", "error");
    return;
  }
  let preview = currentPreview;
  // 一旦发出确认，失败时只能核实结果或重试。不能再承诺取消后没有改动。
  currentPreview = null;
  previewPanel.hidden = true;
  setBusy(true);
  showStatus("正在重新核对两端内容并执行覆盖...", "");
  try {
    let result = await sendToBackground("confirmFirstSync", { preview });
    await assertActionSession(actionSessionId);
    if (!result || !result.ok) {
      throw new Error(result && result.message ? result.message : "首次同步覆盖失败，请重试");
    }
    if (result.stale) {
      showPreview(normalizePreview(result.preview, preview.mode));
      showStatus("内容在预览后发生变化，删除数量和影响已刷新，请重新确认。", "error");
      return;
    }
    let replaced = Boolean(replacementPairId);
    if (replaced) {
      clearReplacementSelection();
    }
    await refreshStateWithoutBusy();
    showStatus(replaced ? "目录替换完成，新的目录对已建立。" : "覆盖完成，目录对已建立。", "success");
  } catch (err) {
    try {
      await refreshStateWithoutBusy();
    } catch (refreshError) {
      showLoginOnly(false);
    }
    showStatus(err.message || "首次同步覆盖失败，请重试", "error");
  } finally {
    setBusy(false);
    await finishActionSession();
  }
}

async function retrySyncPair (pairId) {
  await runMergeAction("retrySyncPair", { pairId }, "目录对首次同步已完成。");
}

async function runMergeAction (code, data, successMessage) {
  if (busy) {
    return;
  }
  let actionSessionId = captureActionSession();
  setBusy(true);
  showStatus("正在合并两端书签，请勿关闭设置页...", "");
  try {
    let result = await sendToBackground(code, data);
    await assertActionSession(actionSessionId);
    if (!result || !result.ok) {
      throw new Error(result && result.message ? result.message : "同步失败，请重试");
    }
    if (result.stale && result.preview) {
      showPreview(normalizePreview(result.preview, "KEEP_APP"));
      showStatus("Chrome 内容在确认后发生变化，已刷新预览，请重新确认。", "error");
      return;
    }
    let replaced = Boolean(data && data.replacePairId);
    if (replaced) {
      clearReplacementSelection();
    }
    await refreshStateWithoutBusy();
    if (result.skipped || result.partial) {
      showStatus(result.message || "首次同步尚未全部完成，请查看目录对状态。", "error");
    } else {
      showStatus(successMessage, "success");
    }
  } catch (err) {
    try {
      await refreshStateWithoutBusy();
    } catch (refreshError) {
      showLoginOnly(false);
    }
    showStatus(err.message || "同步失败，请重试", "error");
  } finally {
    setBusy(false);
    await finishActionSession();
  }
}

function openLoginWindow () {
  if (busy || loginWindowId !== null) {
    return;
  }
  setBusy(true);
  showStatus("请在新窗口完成登录，登录成功后会自动刷新。", "");
  chrome.windows.create({
    type: "popup",
    url: bookmarkHost + "/manage/sso/auth",
    width: 520,
    height: 720
  }, function (window) {
    setBusy(false);
    if (chrome.runtime.lastError || !window || !Number.isInteger(window.id)) {
      showStatus("登录窗口打开失败，请重试。", "error");
      return;
    }
    loginWindowId = window.id;
  });
}

function handleWindowRemoved (windowId) {
  if (windowId !== loginWindowId) {
    return;
  }
  loginWindowId = null;
  window.setTimeout(refreshState, 300);
}

function handleRuntimeMessage (message) {
  if (!message) {
    return;
  }
  if (message.code === "bookmarkLoginCompleted") {
    window.setTimeout(refreshState, 300);
  } else if (message.code === "syncStateChanged") {
    schedulePairRefresh();
  }
}

function handleStorageChange (changes, areaName) {
  if (areaName !== "local") {
    return;
  }
  if (changes.token || changes.syncSessionUuid) {
    stateRequestSerial += 1;
    currentSessionId = null;
    invalidateSessionSelections();
    if (busy) {
      sessionRefreshQueued = true;
    } else {
      window.setTimeout(refreshState, 100);
    }
    return;
  }
  let pairChanged = Object.keys(changes).some(function (key) {
    return key.startsWith("syncPair:") || key.startsWith("syncPending:");
  });
  if (pairChanged) {
    schedulePairRefresh();
  }
}

function schedulePairRefresh () {
  if (busy) {
    return;
  }
  if (pairRefreshTimer !== null) {
    window.clearTimeout(pairRefreshTimer);
  }
  pairRefreshTimer = window.setTimeout(function () {
    pairRefreshTimer = null;
    refreshPairsOnly();
  }, 120);
}

async function refreshPairsOnly () {
  if (busy) {
    return;
  }
  let requestId = ++stateRequestSerial;
  try {
    let state = await readState();
    if (requestId !== stateRequestSerial) {
      return;
    }
    if (!state.authenticated || !state.bookmarksPermission) {
      await renderState(state);
      return;
    }
    renderSavedPairs(state.pairs || [], state.pendings || []);
    syncAllButton.disabled = (state.pairs || []).length === 0;
  } catch (err) {
    // 状态刷新失败不覆盖设置表单当前输入，下一次存储或消息事件会再次尝试。
  }
}

async function refreshStateWithoutBusy () {
  let requestId = ++stateRequestSerial;
  let state = await readState();
  if (requestId === stateRequestSerial) {
    await renderState(state);
  }
}

function requestPermission () {
  return new Promise(function (resolve, reject) {
    chrome.permissions.request({ permissions: ["bookmarks"] }, function (granted) {
      if (chrome.runtime.lastError) {
        reject(new Error(chrome.runtime.lastError.message));
        return;
      }
      resolve(Boolean(granted));
    });
  });
}

function getChromeDirectories () {
  return new Promise(function (resolve, reject) {
    chrome.bookmarks.getTree(function (tree) {
      if (chrome.runtime.lastError || !Array.isArray(tree) || tree.length === 0) {
        reject(new Error("读取 Chrome 书签目录失败"));
        return;
      }
      let directories = [];
      let roots = Array.isArray(tree[0].children) ? tree[0].children : [];
      roots.forEach(function (node) {
        visitChromeDirectory(node, 0, directories);
      });
      resolve(directories);
    });
  });
}

function visitChromeDirectory (node, depth, directories) {
  if (!node || typeof node.url === "string" || node.id === "0" || !isWritableChromeNode(node)) {
    return;
  }
  directories.push({
    id: String(node.id),
    name: typeof node.title === "string" && node.title ? node.title : "未命名目录",
    depth
  });
  let children = Array.isArray(node.children) ? node.children : [];
  children.forEach(function (child) {
    visitChromeDirectory(child, depth + 1, directories);
  });
}

function isWritableChromeNode (node) {
  return !node.unmodifiable && node.folderType !== "managed";
}

function renderDirectoryOptions (select, directories) {
  let previous = select.value;
  select.textContent = "";
  directories.forEach(function (item) {
    let option = document.createElement("option");
    option.value = String(item.id);
    option.textContent = "　".repeat(item.depth) + item.name;
    select.appendChild(option);
  });
  if (directories.some(function (item) { return String(item.id) === previous; })) {
    select.value = previous;
  } else if (directories.length > 0) {
    select.value = String(directories[0].id);
  }
}

function setBusy (value) {
  busy = value;
  refreshButton.disabled = value;
  syncAllButton.disabled = value || !hasSyncPairs;
  loginButton.disabled = value;
  permissionButton.disabled = value;
  setupForm.querySelectorAll("select, input").forEach(function (control) {
    control.disabled = value;
  });
  startButton.disabled = value || !setupAvailable;
  cancelPreviewButton.disabled = value;
  confirmPreviewButton.disabled = value || !currentPreview;
  cancelReplacementSelectionButton.disabled = value;
  pairList.querySelectorAll("button").forEach(function (button) {
    button.disabled = value || button.dataset.paused === "true";
  });
}

function showStatus (message, kind) {
  statusElement.textContent = message || "";
  statusElement.className = "status" + (kind ? " " + kind : "");
  statusElement.hidden = !message;
}

function captureActionSession () {
  return currentSessionId;
}

async function assertActionSession (sessionId) {
  if (!sessionId) {
    throw new Error("登录账号已变化，已忽略上一账号的操作结果");
  }
  let current = await sendToBackground("getSyncSession", null);
  if (!current || !current.ok || current.sessionId !== sessionId) {
    throw new Error("登录账号已变化，已忽略上一账号的操作结果");
  }
}

async function finishActionSession () {
  if (sessionRefreshQueued) {
    sessionRefreshQueued = false;
    await refreshState();
  }
}

function sendToBackground (code, data) {
  return new Promise(function (resolve, reject) {
    chrome.runtime.sendMessage({ code, data, sessionId: currentSessionId, receiver: "background" }, function (response) {
      if (chrome.runtime.lastError) {
        reject(new Error(chrome.runtime.lastError.message));
        return;
      }
      resolve(response);
    });
  });
}
