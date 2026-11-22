var refreshButton = document.getElementById("refresh");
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
var pendingPanel = document.getElementById("pendingPanel");
var pendingMessage = document.getElementById("pendingMessage");
var retryButton = document.getElementById("retry");
var pairPanel = document.getElementById("pairPanel");
var chromePairName = document.getElementById("chromePairName");
var appPairName = document.getElementById("appPairName");
var pairSummary = document.getElementById("pairSummary");
var pairTree = document.getElementById("pairTree");
var syncNowButton = document.getElementById("syncNow");
var pairSyncStatus = document.getElementById("pairSyncStatus");

var busy = false;
var loginWindowId = null;

refreshButton.addEventListener("click", refreshState);
loginButton.addEventListener("click", openLoginWindow);
permissionButton.addEventListener("click", requestBookmarksPermission);
setupForm.addEventListener("submit", startSyncPair);
retryButton.addEventListener("click", retrySyncPair);
syncNowButton.addEventListener("click", syncNow);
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
    let state = await sendToBackground("getSyncState", null);
    if (!state || !state.ok) {
      throw new Error(state && state.message ? state.message : "读取同步状态失败");
    }
    await renderState(state);
  } catch (err) {
    showLoginOnly(false);
    showStatus(err.message || "读取同步状态失败，请重试", "error");
  } finally {
    setBusy(false);
  }
}

async function renderState (state) {
  if (!state.authenticated) {
    showLoginOnly(true);
    showStatus("请先登录签签世界后再设置同步。", "");
    return;
  }

  if (state.pair) {
    renderPair(state.pair);
    return;
  }

  if (!state.bookmarksPermission) {
    showPermissionOnly();
    showStatus("尚未获得 Chrome 书签访问权限。", "");
    return;
  }

  let chromeDirectories = await getChromeDirectories();
  showSetup(state.appDirectories || [], chromeDirectories, state.pending);
}

function showLoginOnly (show) {
  loginPanel.hidden = !show;
  permissionPanel.hidden = true;
  setupPanel.hidden = true;
  pairPanel.hidden = true;
}

function showPermissionOnly () {
  loginPanel.hidden = true;
  permissionPanel.hidden = false;
  setupPanel.hidden = true;
  pairPanel.hidden = true;
}

function showSetup (appDirectories, chromeDirectories, pending) {
  loginPanel.hidden = true;
  permissionPanel.hidden = true;
  pairPanel.hidden = true;
  setupPanel.hidden = false;
  renderDirectoryOptions(chromeDirectorySelect, chromeDirectories);
  renderDirectoryOptions(appDirectorySelect, appDirectories);

  let noDirectories = appDirectories.length === 0 || chromeDirectories.length === 0;
  if (noDirectories) {
    showStatus(appDirectories.length === 0 ? "签签世界没有可选择的书签目录。" : "Chrome 没有可写的书签目录。", "error");
  } else {
    showStatus("", "");
  }

  if (pending) {
    setupForm.hidden = true;
    pendingPanel.hidden = false;
    pendingMessage.textContent = pending.lastError || "上次同步在完成前中断，可继续重试。";
    retryButton.disabled = busy;
  } else {
    setupForm.hidden = noDirectories;
    pendingPanel.hidden = true;
    startButton.disabled = busy || noDirectories;
  }
}

function renderPair (pair) {
  loginPanel.hidden = true;
  permissionPanel.hidden = true;
  setupPanel.hidden = true;
  pairPanel.hidden = false;
  chromePairName.textContent = pair.chromeRootTitle || pair.chromeRootId;
  appPairName.textContent = pair.appRootTitle || String(pair.appRootBookmarkId);
  let nodeCount = countNodes(pair.tree);
  pairSummary.textContent = "已保存稳定对应关系 " + pair.itemCount + " 条，应用侧投影共 " + nodeCount + " 个节点。";
  renderPairTree(pair.tree || []);
  if (pair.lastSyncError) {
    pairSyncStatus.textContent = pair.lastSyncError;
    pairSyncStatus.className = "syncStatus error";
    syncNowButton.textContent = "重试同步";
  } else {
    pairSyncStatus.textContent = pair.lastSyncedAt
      ? "上次同步成功：" + formatTime(pair.lastSyncedAt)
      : "建立目录对后尚未执行日常同步。";
    pairSyncStatus.className = "syncStatus";
    syncNowButton.textContent = "立即同步";
  }
  syncNowButton.disabled = busy;
  showStatus("", "");
}

function formatTime (value) {
  let date = new Date(value);
  if (!Number.isFinite(date.getTime())) {
    return "未知时间";
  }
  return date.toLocaleString("zh-CN", { hour12: false });
}

async function syncNow () {
  if (busy) {
    return;
  }
  setBusy(true);
  syncNowButton.textContent = "正在同步...";
  showStatus("正在同步两端书签，请勿关闭设置页...", "");
  let lastError = null;
  try {
    for (let attempt = 0; attempt < 3; attempt++) {
      try {
        let result = await sendToBackground("syncNow", null);
        if (!result || !result.ok) {
          throw new Error(result && result.message ? result.message : "同步失败，请重试");
        }
        if (result.pair) {
          renderPair(result.pair);
        }
        showStatus("同步完成，两端书签已更新。", "success");
        return;
      } catch (err) {
        lastError = err;
        if (attempt < 2) {
          showStatus("同步尚未完成，正在继续处理...", "");
          await delay(250);
        }
      }
    }
    showStatus(lastError && lastError.message ? lastError.message : "同步失败，请重试", "error");
    let state = await sendToBackground("getSyncState", null);
    if (state && state.ok && state.pair) {
      renderPair(state.pair);
    }
  } finally {
    setBusy(false);
    if (pairPanel.hidden === false) {
      syncNowButton.disabled = false;
    }
  }
}

function delay (milliseconds) {
  return new Promise(function (resolve) {
    window.setTimeout(resolve, milliseconds);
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

function renderPairTree (nodes) {
  pairTree.textContent = "";
  if (!Array.isArray(nodes) || nodes.length === 0) {
    let empty = document.createElement("p");
    empty.className = "empty";
    empty.textContent = "所选目录当前没有子项。";
    pairTree.appendChild(empty);
    return;
  }
  let root = document.createElement("ul");
  appendTreeNodes(root, nodes);
  pairTree.appendChild(root);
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
  await runMergeAction("startSyncPair", {
    chromeRootId,
    appRootBookmarkId
  });
}

async function retrySyncPair () {
  await runMergeAction("retrySyncPair", null);
}

async function runMergeAction (code, data) {
  if (busy) {
    return;
  }
  setBusy(true);
  setupForm.hidden = true;
  pendingPanel.hidden = true;
  showStatus("正在合并两端书签，请勿关闭设置页...", "");
  try {
    let result = await sendToBackground(code, data);
    if (!result || !result.ok) {
      throw new Error(result && result.message ? result.message : "同步失败，请重试");
    }
    if (result.pair) {
      renderPair(result.pair);
      showStatus("目录对已建立，首次同步已完成。", "success");
    }
  } catch (err) {
    showStatus(err.message || "同步失败，请重试", "error");
    let state = await sendToBackground("getSyncState", null);
    if (state && state.ok && !state.authenticated) {
      showLoginOnly(true);
    } else if (state && state.ok && state.pending) {
      pendingPanel.hidden = false;
      setupForm.hidden = true;
      pendingMessage.textContent = state.pending.lastError || err.message || "同步尚未完成，请重试。";
    } else {
      setupForm.hidden = false;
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
  if (message && message.code === "bookmarkLoginCompleted") {
    window.setTimeout(refreshState, 300);
  }
}

function handleStorageChange (changes, areaName) {
  if (areaName === "local" && changes.token) {
    window.setTimeout(refreshState, 100);
  }
}

async function refreshStateWithoutBusy () {
  let state = await sendToBackground("getSyncState", null);
  if (!state || !state.ok) {
    throw new Error(state && state.message ? state.message : "读取同步状态失败");
  }
  await renderState(state);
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
    id: node.id,
    name: typeof node.title === "string" && node.title ? node.title : "未命名目录",
    depth: depth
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
  loginButton.disabled = value;
  permissionButton.disabled = value;
  startButton.disabled = value;
  retryButton.disabled = value;
  syncNowButton.disabled = value;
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
