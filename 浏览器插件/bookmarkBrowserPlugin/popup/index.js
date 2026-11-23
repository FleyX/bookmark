var login = document.getElementById("login");
var action = document.getElementById("action");
var feedback = document.getElementById("content");
var versionStatus = document.getElementById("versionStatus");
var newestVersion = document.getElementById("newestVersion");
var openSidePanel = document.getElementById("openSidePanel");
var VERSION_QUERY_TIMEOUT_MS = 8000;
var sidePanelWindowId = null;
var sidePanelOpening = false;

login.href = bookmarkHost + "/manage/sso/auth";
document.getElementById("version").textContent = chrome.runtime.getManifest().version;
document.getElementById("about").href = bookmarkHost + "/public/about";
document.getElementById("openBookmark").href = bookmarkHost + "/";
newestVersion.href = bookmarkHost + "/static/bookmarkBrowserPlugin.zip";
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
  chrome.runtime.openOptionsPage().catch(function () {
    setFeedback("书签同步设置打开失败，请重试");
  });
});

/**
 * 查询服务端公布的插件版本
 */
async function refreshLatestVersion () {
  versionStatus.textContent = "正在查询最新版本...";
  newestVersion.hidden = true;
  let controller = new AbortController();
  let timer = window.setTimeout(() => controller.abort(), VERSION_QUERY_TIMEOUT_MS);
  try {
    let response = await fetch(bookmarkHost + "/bookmark/api/common/config/global", {
      method: "GET",
      headers: {
        "Accept": "application/json"
      },
      credentials: "omit",
      signal: controller.signal
    });
    if (!response.ok) {
      throw new Error("版本查询请求失败");
    }
    let result = await response.json();
    let publishedVersion = getPublishedPluginVersion(result);
    if (!publishedVersion) {
      throw new Error("版本查询响应无效");
    }
    versionStatus.textContent = "服务端最新版本：" + publishedVersion;
    newestVersion.hidden = false;
  } catch (err) {
    versionStatus.textContent = "暂时无法查询最新版本";
    newestVersion.hidden = true;
  } finally {
    window.clearTimeout(timer);
  }
}

/**
 * 读取服务端公布的有效插件版本
 * @param {*} result
 * @returns {string|null}
 */
function getPublishedPluginVersion (result) {
  if (!result || result.code !== 1 || !result.data || !result.data.map) {
    return null;
  }
  let publishedVersion = result.data.map.pluginVersion;
  if (typeof publishedVersion !== "string" || publishedVersion.trim() === "") {
    return null;
  }
  return publishedVersion;
}

/**
 * 读取后台登录状态
 */
async function refreshSession () {
  hideSessionActions();
  setFeedback("正在读取登录状态...");
  let res = await sendToBg("getToken");
  if (res && res.ok) {
    renderSession(res.authenticated);
    setFeedback("");
  } else {
    renderSession(false);
    setFeedback("登录状态读取失败，请重新打开插件");
  }
}

/**
 * 退出登录
 */
document.getElementById("logout").addEventListener("click", async () => {
  let logout = document.getElementById("logout");
  logout.disabled = true;
  setFeedback("正在退出登录...");
  let res = await sendToBg("clearToken");
  logout.disabled = false;
  if (res && res.ok && !res.authenticated) {
    renderSession(false);
    setFeedback("已退出登录");
  } else {
    renderSession(true);
    setFeedback("退出失败，请重试");
  }
});

/**
 * 切换登录状态
 * @param {*} authenticated
 */
function renderSession (authenticated) {
  action.style.display = authenticated ? "block" : "none";
  login.style.display = authenticated ? "none" : "block";
}

function hideSessionActions () {
  action.style.display = "none";
  login.style.display = "none";
}

/**
 * 显示操作反馈
 * @param {*} message
 */
function setFeedback (message) {
  feedback.innerText = message;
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
