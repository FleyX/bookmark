importScripts("static/js/config.js");

chrome.runtime.onInstalled.addListener(() => {
  chrome.contextMenus.create(
    {
      title: '添加到书签',
      id: "addBookmark",
    },
    () => console.debug("创建右键菜单成功")
  );
});



chrome.contextMenus.onClicked.addListener(async function (info, tab) {
  let body = {
    name: tab.title,
    url: tab.url,
    iconUrl: tab.favIconUrl
  };
  sendToContent(tab.id, { code: "addBookmark", data: body, token: await getVal("token") });
});


// 接收content/popup发送的消息
chrome.runtime.onMessage.addListener(function (data, sender, sendResponse) {
  if (!data || data.receiver !== "background") {
    return;
  }

  let trusted = false;
  if (data.code == 'setToken') {
    trusted = isTrustedLoginContentSender(sender);
  } else if (data.code == 'getToken' || data.code == "clearToken") {
    trusted = isTrustedPopupSender(sender);
  }
  if (!trusted) {
    return;
  }

  handleSessionMessage(data.code, data.data).then(sendResponse, () => sendResponse({ ok: false }));
  return true;
})

async function handleSessionMessage (code, data) {
  if (code == 'setToken') {
    if (!checkTokenValid(data)) {
      return { ok: false };
    }
    await setVal("token", data);
    return { ok: true, authenticated: true };
  } else if (code == 'getToken') {
    let token = await getVal("token");
    return { ok: true, authenticated: Boolean(token) };
  } else if (code == "clearToken") {
    await clearVal("token");
    return { ok: true, authenticated: false };
  }
  return { ok: false };
}

function isTrustedPopupSender (sender) {
  if (!sender || sender.id !== chrome.runtime.id || sender.tab) {
    return false;
  }
  return sender.url === chrome.runtime.getURL("popup/index.html");
}

function isTrustedLoginContentSender (sender) {
  if (!sender || sender.id !== chrome.runtime.id || !sender.tab || sender.frameId !== 0) {
    return false;
  }
  try {
    // SPA 跳转后 sender.url 仍然可能是文档最初加载的地址。
    let tabUrl = new URL(sender.tab.url);
    return new URL(sender.url).origin === bookmarkOrigin &&
      tabUrl.origin === bookmarkOrigin &&
      tabUrl.pathname.replace(/\/+$/, "") === "/manage/sso/auth";
  } catch (err) {
    return false;
  }
}

/**
 * 向content发送消息
 * @param {*} tabId 
 * @param {*} data 
 */
function sendToContent (tabId, data) {
  data.receiver = "content";
  chrome.tabs.sendMessage(tabId, data, () => {
    void chrome.runtime.lastError;
  })
}

/**
 * 设置值
 * @param {*} key 
 * @param {*} val 
 * @returns 
 */
function setVal (key, val) {
  return new Promise((resolve, reject) => {
    chrome.storage.local.set({ [key]: val }, function () {
      if (chrome.runtime.lastError) {
        reject(new Error(chrome.runtime.lastError.message));
        return;
      }
      resolve();
    })
  })
}

/**
 * 获取值
 * @param {*} key 
 * @returns 
 */
function getVal (key) {
  return new Promise((resolve, reject) => {
    chrome.storage.local.get([key], function (res) {
      if (chrome.runtime.lastError) {
        reject(new Error(chrome.runtime.lastError.message));
        return;
      }
      let value = res[key];
      if (key === 'token' && !checkTokenValid(value)) {
        value = null;
      }
      resolve(value);
    })
  })
}

function clearVal (key) {
  return new Promise((resolve, reject) => {
    chrome.storage.local.remove(key, function () {
      if (chrome.runtime.lastError) {
        reject(new Error(chrome.runtime.lastError.message));
        return;
      }
      resolve();
    })
  })
}

/**
 * 检查token是否有效
 * @param {*} token 
 * @returns 
 */
function checkTokenValid (token) {
  try {
    if (typeof token !== "string") {
      return false;
    }
    let parts = token.trim().split(".");
    if (parts.length !== 3 || !parts[0] || !parts[1] || !parts[2]) {
      return false;
    }
    let base64 = parts[1].replace(/-/g, "+").replace(/_/g, "/");
    base64 += "=".repeat((4 - base64.length % 4) % 4);
    let content = JSON.parse(atob(base64));
    return content && typeof content.exp === "number" && Number.isFinite(content.exp) && content.exp > Date.now() / 1000;
  } catch (err) {
    return false;
  }
}
