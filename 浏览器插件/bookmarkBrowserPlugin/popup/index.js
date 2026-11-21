var login = document.getElementById("login");
var action = document.getElementById("action");
var feedback = document.getElementById("content");

(async () => {
  //初始化
  login.href = bookmarkHost + "/manage/sso/auth";
  document.getElementById("version").innerText = version;
  document.getElementById("about").href = bookmarkHost + "/public/about";
  await refreshSession();
  let newestBlock = document.getElementById("newestVersion");
  newestBlock.href = bookmarkHost + "/static/bookmarkBrowserPlugin.zip";
  let res = await axios.get("/common/config/global");
  newestBlock.innerText = res.data.data.map.pluginVersion;
})();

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
