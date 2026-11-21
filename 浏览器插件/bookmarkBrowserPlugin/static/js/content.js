console.debug('注入了页面');

var bookmarkInfo = null;
var addBlockDiv = null;
var iframe = null;

/**
 * 接收当前注入页面传来的消息
 */
window.addEventListener('message', async function (event) {
  if (!event.data || event.data.code === undefined) {
    return;
  }
  if (event.data.code === 'getBookmarkData') {
    iframe.contentWindow.postMessage({ code: "addBookmarkAction", data: bookmarkInfo }, "*");
  } else if (event.data.code === 'setToken') {
    if (!isTrustedSetTokenMessage(event)) {
      return;
    }
    let response = await sendToBg(event.data);
    if (response && response.ok && response.authenticated) {
      sendToPage({ code: "setTokenOk" }, bookmarkOrigin);
    }
  } else if (event.data.code == 'closeIframe') {
    addBlockDiv.remove();
  }
});


/**
 * 接收content/background发送的消息
 */
chrome.runtime.onMessage.addListener(async (data, sender, sendResponse) => {
  if (!data || !data.code || data.receiver != "content") {
    return;
  }
  sendResponse("ok");
  if (data.code == 'addBookmark') {
    await addBookmark(data);
  }
});

async function addBookmark (data) {
  if (!checkTokenValid(data.token)) {
    alert("登陆失效，请登陆后，重试");
    window.open(bookmarkHost + "/manage/sso/auth");
    return;
  }
  //新增书签
  try {
    if (data.data.iconUrl) {
      let icon = await axios.get(data.data.iconUrl, { responseType: 'arraybuffer' });
      data.data.icon = `data:` + icon.headers['content-type'] + ';base64,' + window.btoa(String.fromCharCode(...new Uint8Array(icon.data)));
    }
  } catch (error) {
    console.error("图标获取失败");
  }
  bookmarkInfo = data.data;
  addBlockDiv = document.createElement("div");
  addBlockDiv.setAttribute("style", "position:fixed;width:100%;height:100vh;z-index:100000;left:0;top:0;background:rgba(211, 211, 205, 0.8)");
  document.getElementsByTagName("body")[0].appendChild(addBlockDiv);
  iframe = document.createElement("iframe");
  iframe.src = bookmarkHost + "/noHead/addBookmark?token=" + data.token;
  iframe.setAttribute("style", "width:640px;display:block;height:80vh;margin:0 auto;margin-top:10vh;padding:0;border:0;border-radius:10px");
  addBlockDiv.appendChild(iframe);
}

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
 */
function sendToPage (data, targetOrigin) {
  data.receiver = "page";
  window.postMessage(data, targetOrigin);
}

/**
 * 检查token是否有效
 * @param {*} token 
 * @returns 
 */
function checkTokenValid (token) {
  try {
    if (token && token.trim().length > 0) {
      //检查token是否还有效
      let content = JSON.parse(window.atob(token.split(".")[1]));
      if (content.exp > Date.now() / 1000) {
        return true;
      }
    }
  } catch (err) {
    return false;
  }
  return false;
}