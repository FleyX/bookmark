var DRAFT_HASH_PREFIX = "#draft=";
var DRAFT_KEY_PREFIX = "bookmarkDraft:";
var UUID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;

var closeButton = document.getElementById("close");
var loadingStatus = document.getElementById("loadingStatus");
var loginPanel = document.getElementById("loginPanel");
var loginMessage = document.getElementById("loginMessage");
var loginButton = document.getElementById("loginButton");
var errorPanel = document.getElementById("errorPanel");
var errorMessage = document.getElementById("errorMessage");
var form = document.getElementById("bookmarkForm");
var nameInput = document.getElementById("bookmarkName");
var urlInput = document.getElementById("bookmarkUrl");
var pathSelect = document.getElementById("bookmarkPath");
var feedback = document.getElementById("feedback");
var retryButton = document.getElementById("retry");
var cancelButton = document.getElementById("cancel");
var saveButton = document.getElementById("save");

var loadedToken = null;
var sessionInvalidated = false;
var directoriesLoaded = false;
var saving = false;
var saved = false;
var loginOpening = false;
var loginTabId = null;

closeButton.addEventListener("click", closeWindow);
cancelButton.addEventListener("click", closeWindow);
retryButton.addEventListener("click", loadDirectories);
loginButton.addEventListener("click", openLoginWindow);
form.addEventListener("submit", saveBookmark);
chrome.tabs.onRemoved.addListener(handleLoginTabRemoved);
chrome.runtime.onMessage.addListener(handleRuntimeMessage);
chrome.storage.onChanged.addListener(function (changes, area) {
  // 访客在本窗口发起的首次登录由匹配的登录标签通知继续。
  if (area === "local" && changes.token && changes.token.oldValue) {
    invalidateDraft();
  }
});

function invalidateDraft () {
  sessionInvalidated = true;
  directoriesLoaded = false;
  loadedToken = null;
  nameInput.value = "";
  urlInput.value = "";
  pathSelect.replaceChildren();
  pathSelect.disabled = true;
  saveButton.disabled = true;
  closeButton.disabled = false;
  showError("登录状态已变化，本次收藏窗口已失效。请返回网页后重新收藏。");
}

function reportSessionExpired (sessionId) {
  invalidateDraft();
  chrome.runtime.sendMessage({ code: "bookmarkSessionExpired", receiver: "background", data: sessionId }, function () {
    void chrome.runtime.lastError;
  });
}

init();

async function init () {
  let hash = window.location.hash;
  if (hash === "#unsupported") {
    showError("无法收藏此页面。请仅在普通 HTTP 或 HTTPS 网页上使用右键收藏。");
    return;
  }
  if (hash === "#open-failed") {
    showError("收藏窗口打开失败，请返回网页后重试。");
    return;
  }
  if (!hash.startsWith(DRAFT_HASH_PREFIX)) {
    showError("收藏信息已失效，请返回网页后重新收藏。");
    return;
  }

  let draftId = hash.slice(DRAFT_HASH_PREFIX.length);
  if (!UUID_PATTERN.test(draftId)) {
    showError("收藏信息无效，请返回网页后重新收藏。");
    return;
  }

  let draftKey = DRAFT_KEY_PREFIX + draftId;
  let draft;
  try {
    draft = await getSessionDraft(draftKey);
  } catch (err) {
    showError("收藏信息读取失败，请返回网页后重试。");
    return;
  }
  try {
    await removeSessionDraft(draftKey);
  } catch (err) {
    showError("收藏信息无法清理，请关闭窗口后重试。");
    return;
  }
  if (!draft || typeof draft.url !== "string" || !isHttpPage(draft.url)) {
    showError("收藏信息已失效，请返回网页后重新收藏。");
    return;
  }

  if (sessionInvalidated) return;
  loadingStatus.hidden = true;
  form.hidden = false;
  nameInput.value = typeof draft.name === "string" ? draft.name : "";
  urlInput.value = draft.url;
  await loadDirectories();
}

async function openLoginWindow () {
  if (loginOpening || loginTabId !== null || saving || saved) {
    return;
  }

  loginOpening = true;
  loginButton.disabled = true;
  loginButton.textContent = "正在打开登录窗口...";
  setFeedback("请在新窗口完成登录。", "");

  let loginWindowId = null;
  try {
    let loginWindow = await createBlankLoginWindow();
    loginWindowId = loginWindow.id;
    let tab = Array.isArray(loginWindow.tabs) ? loginWindow.tabs[0] : null;
    if (!tab || !Number.isInteger(tab.id)) {
      throw new Error("登录窗口没有可用的标签页");
    }
    loginTabId = tab.id;
    await navigateLoginTab(tab.id);
    if (loginTabId !== tab.id) {
      return;
    }
    loginButton.textContent = "等待登录完成...";
    setFeedback("请在新窗口完成登录，登录成功后会自动继续。", "");
  } catch (err) {
    if (loginWindowId !== null) {
      removeWindow(loginWindowId);
    }
    loginTabId = null;
    loginButton.textContent = "重新登录";
    showLogin("登录窗口打开失败，请重试。");
  } finally {
    loginOpening = false;
    loginButton.disabled = loginTabId !== null;
  }
}

function createBlankLoginWindow () {
  return new Promise((resolve, reject) => {
    chrome.windows.create({
      type: "popup",
      url: "about:blank",
      width: 520,
      height: 720
    }, function (window) {
      if (chrome.runtime.lastError || !window || !Number.isInteger(window.id)) {
        reject(new Error("登录窗口打开失败"));
        return;
      }
      resolve(window);
    });
  });
}

function navigateLoginTab (tabId) {
  return new Promise((resolve, reject) => {
    chrome.tabs.update(tabId, { url: bookmarkHost + "/manage/sso/auth" }, function (tab) {
      if (chrome.runtime.lastError || !tab) {
        reject(new Error("登录页面打开失败"));
        return;
      }
      resolve();
    });
  });
}

function removeWindow (windowId) {
  chrome.windows.remove(windowId, function () {
    void chrome.runtime.lastError;
  });
}

function handleLoginTabRemoved (tabId) {
  if (tabId !== loginTabId) {
    return;
  }
  loginTabId = null;
  loginButton.disabled = false;
  loginButton.textContent = "重新登录";
  showLogin("登录窗口已关闭，可重新登录。");
}

function handleRuntimeMessage (data, sender) {
  if (!data || data.receiver !== "bookmark" || data.code !== "bookmarkLoginCompleted") {
    return;
  }
  if (!isTrustedBackgroundSender(sender) || !data.data || !Number.isInteger(data.data.tabId)) {
    return;
  }
  if (data.data.tabId !== loginTabId) {
    return;
  }

  loginTabId = null;
  loginOpening = false;
  loginButton.disabled = false;
  loginButton.textContent = "登录并继续";
  loginPanel.hidden = true;
  setFeedback("登录成功，正在重新读取目录...", "");
  focusCurrentWindow();
  void loadDirectories();
}

function isTrustedBackgroundSender (sender) {
  if (!sender || sender.id !== chrome.runtime.id || sender.tab) {
    return false;
  }
  if (!sender.url) {
    return true;
  }
  return sender.url === chrome.runtime.getURL("background.js");
}

function focusCurrentWindow () {
  let pageWindow = window;
  chrome.windows.getCurrent(function (currentWindow) {
    if (chrome.runtime.lastError || !currentWindow || !Number.isInteger(currentWindow.id)) {
      pageWindow.focus();
      return;
    }
    chrome.windows.update(currentWindow.id, { focused: true }, function () {
      void chrome.runtime.lastError;
    });
  });
}

async function loadDirectories () {
  if (sessionInvalidated || saving || saved) {
    return;
  }
  directoriesLoaded = false;
  loadedToken = null;
  pathSelect.innerHTML = "";
  pathSelect.disabled = true;
  saveButton.disabled = true;
  retryButton.hidden = true;
  loginPanel.hidden = true;
  setFeedback("正在读取目录...", "");

  let token, sessionId;
  try {
    ({ token, sessionId } = await getStoredSession());
    if (sessionInvalidated) return;
  } catch (err) {
    showDirectoryError("登录状态读取失败，请重试。");
    return;
  }
  if (!token) {
    showLogin("尚未登录或登录已过期。");
    return;
  }

  let response;
  try {
    response = await requestJson(bookmarkHost + "/bookmark/api/bookmark/currentUser", {
      method: "GET",
      headers: { "jwt-token": token }
    });
  } catch (err) {
    showDirectoryError("目录读取失败，请重试。");
    return;
  }
  if (sessionInvalidated) return;
  if (response.code === -1) {
    reportSessionExpired(sessionId);
    return;
  }
  if (response.code !== 1 || !response.data || typeof response.data !== "object") {
    showDirectoryError(response.message || "目录读取失败，请重试。");
    return;
  }

  renderDirectories(buildDirectoryList(response.data));
  loadedToken = token;
  directoriesLoaded = true;
  pathSelect.disabled = false;
  saveButton.disabled = false;
  retryButton.hidden = true;
  setFeedback("", "");
}

async function saveBookmark (event) {
  event.preventDefault();
  if (saving || saved || !directoriesLoaded || !form.reportValidity()) {
    return;
  }
  if (!isHttpPage(urlInput.value)) {
    setFeedback("请输入 HTTP 或 HTTPS 网址。", "error");
    urlInput.focus();
    return;
  }

  saving = true;
  saveButton.disabled = true;
  closeButton.disabled = true;
  cancelButton.disabled = true;
  retryButton.hidden = true;
  loginPanel.hidden = true;
  setFeedback("正在保存...", "");

  let token, sessionId;
  try {
    ({ token, sessionId } = await getStoredSession());
    if (sessionInvalidated) return;
  } catch (err) {
    saving = false;
    saveButton.disabled = false;
    closeButton.disabled = false;
    cancelButton.disabled = false;
    setFeedback("登录状态读取失败，请重试。", "error");
    return;
  }
  if (!token || token !== loadedToken) {
    invalidateDraft();
    return;
  }

  let response;
  try {
    response = await requestJson(bookmarkHost + "/bookmark/api/bookmark", {
      method: "PUT",
      headers: {
        "Content-Type": "application/json",
        "jwt-token": token
      },
      body: JSON.stringify({
        name: nameInput.value,
        url: urlInput.value,
        type: 0,
        path: pathSelect.value
      })
    });
  } catch (err) {
    saving = false;
    saveButton.disabled = false;
    closeButton.disabled = false;
    cancelButton.disabled = false;
    setFeedback("保存失败，请检查网络后重试。", "error");
    return;
  }
  if (sessionInvalidated) return;
  if (response.code === 1) {
    saved = true;
    setFeedback("添加成功，窗口即将关闭。", "success");
    window.setTimeout(closeWindow, 500);
    return;
  }
  if (response.code === -1) {
    reportSessionExpired(sessionId);
    return;
  }

  saving = false;
  saveButton.disabled = false;
  closeButton.disabled = false;
  cancelButton.disabled = false;
  setFeedback(response.message || "保存失败，请重试。", "error");
}

function buildDirectoryList (treeData) {
  let directories = [{ path: "", name: "根目录", depth: 0 }];
  let visited = new Set([""]);

  function visit (parentPath, depth) {
    let children = Array.isArray(treeData[parentPath]) ? treeData[parentPath] : [];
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
        path: path,
        name: typeof item.name === "string" ? item.name : "",
        depth: depth + 1
      });
      visit(path, depth + 1);
    });
  }

  visit("", 0);
  return directories;
}

function renderDirectories (directories) {
  pathSelect.innerHTML = "";
  directories.forEach(function (item) {
    let option = document.createElement("option");
    option.value = item.path;
    option.textContent = "　".repeat(item.depth) + item.name;
    pathSelect.appendChild(option);
  });
  pathSelect.value = "";
}

function showDirectoryError (message) {
  loginPanel.hidden = true;
  retryButton.hidden = false;
  setFeedback(message, "error");
}

function showLogin (message) {
  loginMessage.textContent = message;
  loginPanel.hidden = false;
  retryButton.hidden = false;
  saveButton.disabled = true;
  setFeedback(message, "error");
}

function showError (message) {
  loadingStatus.hidden = true;
  form.hidden = true;
  loginPanel.hidden = true;
  errorMessage.textContent = message;
  errorPanel.hidden = false;
}

function setFeedback (message, kind) {
  feedback.textContent = message;
  feedback.className = "capture-feedback" + (kind ? " capture-feedback--" + kind : "");
}

function getSessionDraft (key) {
  return new Promise((resolve, reject) => {
    chrome.storage.session.get([key], function (result) {
      if (chrome.runtime.lastError) {
        reject(new Error(chrome.runtime.lastError.message));
        return;
      }
      resolve(result[key]);
    });
  });
}

function removeSessionDraft (key) {
  return new Promise((resolve, reject) => {
    chrome.storage.session.remove(key, function () {
      if (chrome.runtime.lastError) {
        reject(new Error(chrome.runtime.lastError.message));
        return;
      }
      resolve();
    });
  });
}

function getStoredSession () {
  return new Promise((resolve, reject) => {
    chrome.storage.local.get(["token", "syncSessionUuid"], function (result) {
      if (chrome.runtime.lastError) {
        reject(new Error(chrome.runtime.lastError.message));
        return;
      }
      resolve({ token: result.token, sessionId: result.syncSessionUuid });
    });
  });
}

async function requestJson (url, options) {
  let response = await fetch(url, { ...options, redirect: "error" });
  if (!response.ok) {
    throw new Error("请求失败");
  }
  let result = await response.json();
  if (!result || typeof result.code !== "number") {
    throw new Error("响应格式无效");
  }
  return result;
}

function isHttpPage (url) {
  try {
    let protocol = new URL(url).protocol;
    return protocol === "http:" || protocol === "https:";
  } catch (err) {
    return false;
  }
}

function closeWindow () {
  window.close();
}
