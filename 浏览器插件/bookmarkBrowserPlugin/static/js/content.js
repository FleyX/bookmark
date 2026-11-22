/**
 * 接收签签世界登录契约页面传来的消息
 */
window.addEventListener('message', async function (event) {
  if (!event.data || event.data.code !== 'setToken') {
    return;
  }
  if (!isTrustedSetTokenMessage(event)) {
    return;
  }
  let response = await sendToBg(event.data);
  if (response && response.ok && response.authenticated) {
    sendToPage({ code: "setTokenOk" }, bookmarkOrigin);
  }
});

/**
 * 发送消息给bg
 * @param {*} data 
 */
function sendToBg (data) {
  return new Promise(resolve => {
    chrome.runtime.sendMessage({ code: data.code, data: data.data, receiver: "background" }, response => {
      if (chrome.runtime.lastError) {
        resolve(null);
        return;
      }
      resolve(response);
    });
  });
}

/**
 * 校验登录消息来源
 * @param {*} event
 * @returns
 */
function isTrustedSetTokenMessage (event) {
  if (event.source !== window || event.origin !== bookmarkOrigin || window.top !== window) {
    return false;
  }
  try {
    let url = new URL(window.location.href);
    return url.origin === bookmarkOrigin && url.pathname.replace(/\/+$/, "") === "/manage/sso/auth";
  } catch (err) {
    return false;
  }
}

/**
 * 发消息到页面
 * @param {*} data
 * @param {string} targetOrigin
 */
function sendToPage (data, targetOrigin) {
  data.receiver = "page";
  window.postMessage(data, targetOrigin);
}
