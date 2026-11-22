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

var busy = false;
var loginWindowId = null;
var setupAvailable = false;
var hasSyncPairs = false;
var pairRefreshTimer = null;

refreshButton.addEventListener("click", refreshState);
syncAllButton.addEventListener("click", syncAllNow);
loginButton.addEventListener("click", openLoginWindow);
permissionButton.addEventListener("click", requestBookmarksPermission);
setupForm.addEventListener("submit", startSyncPair);
pairList.addEventListener("click", handlePairAction);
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
  await refreshState();
}

async function refreshState () {
  if (busy) {
    return;
  }
  setBusy(true);
  showStatus("正在读取同步状态...", "");
  try {
    let state = await readState();
    await renderState(state);
  } catch (err) {
    showLoginOnly(false);
    showStatus(err.message || "读取同步状态失败，请重试", "error");
  } finally {
    setBusy(false);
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
  syncAllButton.disabled = true;
  loginPanel.hidden = !show;
  permissionPanel.hidden = true;
  setupPanel.hidden = true;
  pairsPanel.hidden = true;
}

function showPermissionOnly () {
  syncAllButton.disabled = true;
  loginPanel.hidden = true;
  permissionPanel.hidden = false;
  setupPanel.hidden = true;
  pairsPanel.hidden = true;
}

function showMainPanels (appDirectories, chromeDirectories, pairs, pendings) {
  loginPanel.hidden = true;
  permissionPanel.hidden = true;
  setupPanel.hidden = false;
  pairsPanel.hidden = false;
  renderDirectoryOptions(chromeDirectorySelect, chromeDirectories);
  renderDirectoryOptions(appDirectorySelect, appDirectories);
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
  let button = createPairButton(status === "retryable" || status === "partial" ? "重试同步" : "立即同步", "sync", pair.pairId);
  button.className = "primary";
  button.dataset.paused = String(Boolean(pair.overlapPaused));
  button.disabled = busy || pair.overlapPaused;
  actions.appendChild(button);
  let syncStatus = document.createElement("p");
  syncStatus.className = "syncStatus" + (status === "overlap" || status === "retryable" ? " error" : "");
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
  if (pair.overlapPaused) {
    return "overlap";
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
  if (status === "overlap") {
    return "范围重叠已暂停";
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
  if (status === "overlap") {
    return pair.overlapReason || "同步目录范围重叠，请先移开重叠目录";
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
  let badge = document.createElement("span");
  badge.className = "mode";
  badge.textContent = pending.overlapPaused ? "范围重叠已暂停" : "待完成首次同步";
  titleRow.appendChild(title);
  titleRow.appendChild(badge);
  card.appendChild(titleRow);
  card.appendChild(renderPairMeta(pending));

  let message = document.createElement("p");
  message.className = pending.overlapPaused || pending.lastError ? "pendingError" : "hint";
  message.textContent = pending.overlapPaused
    ? (pending.overlapReason || "同步目录范围重叠，请先移开重叠目录")
    : pending.lastError || "上次同步在完成前中断，可继续重试。";
  card.appendChild(message);

  let actions = document.createElement("div");
  actions.className = "syncActions";
  let button = createPairButton("重试同步", "retry", pending.pairId);
  button.className = "primary";
  button.dataset.paused = String(Boolean(pending.overlapPaused));
  button.disabled = busy || pending.overlapPaused;
  actions.appendChild(button);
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
  if (button.dataset.pairAction === "retry") {
    void retrySyncPair(button.dataset.pairId);
  } else if (button.dataset.pairAction === "sync") {
    void syncNow(button.dataset.pairId);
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
  setBusy(true);
  showStatus("正在同步当前配置文件的全部目录对...", "");
  try {
    let result = await sendToBackground("syncNow", null);
    await refreshStateWithoutBusy();
    if (!result || !result.ok) {
      showStatus(result && result.message ? result.message : "同步失败，请重试", "error");
    } else if (result.partialCount > 0) {
      showStatus(result.message + "，请查看失败项。", "");
    } else {
      showStatus(result.message || "同步完成。", "success");
    }
  } catch (err) {
    showStatus(err.message || "同步失败，请重试", "error");
    try {
      await refreshStateWithoutBusy();
    } catch (refreshError) {
      showLoginOnly(false);
    }
  } finally {
    setBusy(false);
  }
}

async function syncNow (pairId) {
  if (busy) {
    return;
  }
  setBusy(true);
  showStatus("正在同步该目录对，请勿关闭设置页...", "");
  try {
    let result = await sendToBackground("syncNow", { pairId });
    await refreshStateWithoutBusy();
    if (!result || !result.ok) {
      showStatus(result && result.message ? result.message : "同步失败，请重试", "error");
    } else if (result.pair && result.pair.syncStatus === "partial") {
      showStatus("部分条目无法同步，其他条目已处理；请查看失败项。", "");
    } else {
      showStatus("同步完成，两端书签已更新。", "success");
    }
  } catch (err) {
    showStatus(err.message || "同步失败，请重试", "error");
    try {
      await refreshStateWithoutBusy();
    } catch (refreshError) {
      showLoginOnly(false);
    }
  } finally {
    setBusy(false);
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
  if (!chromeRootId || !Number.isInteger(appRootBookmarkId)) {
    showStatus("请选择完整的同步目录。", "error");
    return;
  }
  await runMergeAction("startSyncPair", { chromeRootId, appRootBookmarkId }, "目录对已建立，首次同步已完成。");
}

async function retrySyncPair (pairId) {
  await runMergeAction("retrySyncPair", { pairId }, "目录对首次同步已完成。");
}

async function runMergeAction (code, data, successMessage) {
  if (busy) {
    return;
  }
  setBusy(true);
  showStatus("正在合并两端书签，请勿关闭设置页...", "");
  try {
    let result = await sendToBackground(code, data);
    if (!result || !result.ok) {
      throw new Error(result && result.message ? result.message : "同步失败，请重试");
    }
    await refreshStateWithoutBusy();
    showStatus(successMessage, "success");
  } catch (err) {
    showStatus(err.message || "同步失败，请重试", "error");
    try {
      await refreshStateWithoutBusy();
    } catch (refreshError) {
      showLoginOnly(false);
    }
  } finally {
    setBusy(false);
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
  if (changes.token) {
    window.setTimeout(refreshState, 100);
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
  try {
    let state = await readState();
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
  await renderState(await readState());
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
  startButton.disabled = value || !setupAvailable;
  pairList.querySelectorAll("button").forEach(function (button) {
    button.disabled = value || button.dataset.paused === "true";
  });
}

function showStatus (message, kind) {
  statusElement.textContent = message || "";
  statusElement.className = "status" + (kind ? " " + kind : "");
  statusElement.hidden = !message;
}

function sendToBackground (code, data) {
  return new Promise(function (resolve, reject) {
    chrome.runtime.sendMessage({ code, data, receiver: "background" }, function (response) {
      if (chrome.runtime.lastError) {
        reject(new Error(chrome.runtime.lastError.message));
        return;
      }
      resolve(response);
    });
  });
}
