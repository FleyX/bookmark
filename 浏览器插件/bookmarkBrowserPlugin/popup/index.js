var login = document.getElementById("login");
var logout = document.getElementById("logout");
var feedback = document.getElementById("content");
var sessionStatus = document.getElementById("sessionStatus");
var updateRow = document.getElementById("updateRow");
var versionStatus = document.getElementById("versionStatus");
var newestVersion = document.getElementById("newestVersion");
var openSidePanel = document.getElementById("openSidePanel");
var VERSION_QUERY_TIMEOUT_MS = 8000;
var installedVersion = chrome.runtime.getManifest().version;
var sidePanelWindowId = null;
var sidePanelOpening = false;
var sessionRequestId = 0;

login.href = bookmarkHost + "/manage/sso/auth";
document.getElementById("version").textContent = installedVersion;
document.getElementById("about").href = bookmarkHost + "/public/about";
document.getElementById("openBookmark").href = bookmarkHost + "/";
newestVersion.href = bookmarkHost + "/static/bookmarkBrowserPlugin.zip";
chrome.storage.onChanged.addListener(function (changes, area) {
  if (area === "local" && changes.token && (changes.token.newValue || !logout.disabled)) {
    refreshSession();
  }
});
refreshSession();
refreshLatestVersion();
resolveSidePanelWindow();

/**
 * 提前取得窗口 ID，点击时无需等待异步 API，保留用户手势。
 */
function resolveSidePanelWindow () {
  if (!chrome.sidePanel || typeof chrome.sidePanel.open !== "function") {
    openSidePanel.hidden = true;
    return;
  }
  chrome.windows.getCurrent(function (currentWindow) {
    if (chrome.runtime.lastError || !currentWindow || !Number.isInteger(currentWindow.id)) {
      setFeedback("无法确认当前窗口，请重新打开插件");
      return;
    }
    sidePanelWindowId = currentWindow.id;
    openSidePanel.disabled = false;
  });
}

openSidePanel.addEventListener("click", function () {
  if (sidePanelOpening || !Number.isInteger(sidePanelWindowId)) {
    return;
  }
  sidePanelOpening = true;
  setFeedback("");
  openSidePanel.disabled = true;
  chrome.sidePanel.open({ windowId: sidePanelWindowId }).then(function () {
    sidePanelOpening = false;
    openSidePanel.disabled = false;
  }, function () {
    sidePanelOpening = false;
    openSidePanel.disabled = false;
    setFeedback("书签侧栏打开失败，请重试");
  });
});

document.getElementById("openBookmarkSync").addEventListener("click", function () {
  setFeedback("");
  chrome.runtime.openOptionsPage().catch(function () {
    setFeedback("书签同步设置打开失败，请重试");
  });
});

/**
 * 查询所连接站点公布的插件版本（静态 JSON，与本机清单版本逐段比较）
 */
async function refreshLatestVersion () {
  updateRow.hidden = true;
  newestVersion.hidden = true;
  let controller = new AbortController();
  let timer = window.setTimeout(() => controller.abort(), VERSION_QUERY_TIMEOUT_MS);
  try {
    let response = await fetch(bookmarkHost + "/static/version.json", {
      method: "GET",
      headers: {
        "Accept": "application/json"
      },
      credentials: "omit",
      cache: "no-store",
      signal: controller.signal
    });
    if (!response.ok) {
      throw new Error("版本文件请求失败");
    }
    let result = await response.json();
    let publishedVersion = parseVersion(result && result.pluginVersion);
    let localVersion = parseVersion(installedVersion);
    if (!publishedVersion || !localVersion) {
      throw new Error("版本数据无效");
    }
    // 仅发布版本更高时提供更新入口；appVersion 由网页版负责检查
    if (compareVersion(publishedVersion, localVersion) > 0) {
      versionStatus.textContent = "新版本 v" + result.pluginVersion;
      updateRow.classList.add("popup-update--available");
      newestVersion.hidden = false;
      updateRow.hidden = false;
    }
  } catch (err) {
    versionStatus.textContent = "暂时无法检查更新";
    updateRow.classList.remove("popup-update--available");
    updateRow.hidden = false;
  } finally {
    window.clearTimeout(timer);
  }
}

/**
 * 校验版本是否符合 Chrome 扩展清单的版本格式（1-4 段数字，每段 0-65535）
 * @param {*} value
 * @returns {number[]|null}
 */
function parseVersion (value) {
  if (typeof value !== "string" || !/^(?:0|[1-9]\d{0,4})(?:\.(?:0|[1-9]\d{0,4})){0,3}$/.test(value)) {
    return null;
  }
  var segments = value.split(".").map(Number);
  if (segments.some(segment => segment > 65535) || segments.every(segment => segment === 0)) {
    return null;
  }
  return segments;
}

/**
 * 逐段按数字比较版本，缺失分段作零
 * @param {number[]} a
 * @param {number[]} b
 * @returns {number} 1 / 0 / -1
 */
function compareVersion (a, b) {
  for (var i = 0; i < 4; i++) {
    var left = a[i] || 0;
    var right = b[i] || 0;
    if (left !== right) {
      return left > right ? 1 : -1;
    }
  }
  return 0;
}

/**
 * 读取后台登录状态
 */
async function refreshSession () {
  let requestId = ++sessionRequestId;
  hideSessionActions();
  setSessionStatus("正在读取登录状态...");
  let res = await sendToBg("getToken");
  if (requestId !== sessionRequestId) return;
  if (res && res.ok) {
    renderSession(res.authenticated);
    setSessionStatus("");
  } else {
    renderSession(false);
    setSessionStatus("登录状态读取失败，请重新打开插件", true);
  }
}

/**
 * 退出登录
 */
logout.addEventListener("click", async () => {
  let requestId = ++sessionRequestId;
  logout.disabled = true;
  setSessionStatus("正在退出登录...");
  let res = await sendToBg("clearToken");
  logout.disabled = false;
  if (requestId !== sessionRequestId) return;
  if (res && res.ok && !res.authenticated) {
    renderSession(false);
    setSessionStatus(res.revoked ? "已退出登录" : "已在本机退出，未能通知服务器");
  } else {
    renderSession(true);
    setSessionStatus("退出失败，请重试", true);
  }
});

/**
 * 切换登录状态
 * @param {*} authenticated
 */
function renderSession (authenticated) {
  logout.hidden = !authenticated;
  login.hidden = authenticated;
}

function hideSessionActions () {
  logout.hidden = true;
  login.hidden = true;
}

/**
 * 显示账号区状态，与会话加载/读取失败/退出反馈共用，不影响操作反馈区
 * @param {string} message
 * @param {boolean} isError
 */
function setSessionStatus (message, isError = false) {
  sessionStatus.classList.toggle("ext-status--error", isError);
  sessionStatus.textContent = message;
  sessionStatus.hidden = message === "";
}

/**
 * 显示操作反馈（侧栏/设置页打开失败），独立于会话状态
 * @param {*} message
 */
function setFeedback (message) {
  feedback.textContent = message;
  feedback.hidden = message === "";
}

/**
 * 发送消息到后台
 * @param {*} code
 */
function sendToBg (code) {
  return new Promise(resolve => {
    chrome.runtime.sendMessage({ code, data: null, receiver: "background" }, response => {
      if (chrome.runtime.lastError) {
        resolve(null);
        return;
      }
      resolve(response);
    });
  });
}
