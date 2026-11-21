importScripts("static/js/config.js");

var ADD_BOOKMARK_MENU_ID = "addBookmark";
var BOOKMARK_DRAFT_PREFIX = "bookmarkDraft:";

chrome.runtime.onInstalled.addListener(() => {
  chrome.contextMenus.removeAll(function () {
    void chrome.runtime.lastError;
    chrome.contextMenus.create(
      {
        title: '添加到书签',
        id: ADD_BOOKMARK_MENU_ID,
      },
      function () {
        void chrome.runtime.lastError;
      }
    );
  });
});

chrome.contextMenus.onClicked.addListener(async function (info, tab) {
  if (info.menuItemId !== ADD_BOOKMARK_MENU_ID) {
    return;
  }
  if (!tab || !isHttpPage(tab.url)) {
    await openBookmarkErrorWindow("unsupported");
    return;
  }
  await openBookmarkForTab(tab);
});

async function openBookmarkForTab (tab) {
  let draftId = crypto.randomUUID();
  let draftKey = BOOKMARK_DRAFT_PREFIX + draftId;
  try {
    await setSessionVal(draftKey, {
      name: typeof tab.title === "string" && tab.title.trim() ? tab.title : tab.url,
      url: tab.url
    });
    await openBookmarkWindow("#draft=" + draftId);
  } catch (err) {
    await removeSessionVal(draftKey);
    await openBookmarkErrorWindow("open-failed");
  }
}

function openBookmarkWindow (hash) {
  return new Promise((resolve, reject) => {
    chrome.windows.create({
      type: "popup",
      url: chrome.runtime.getURL("bookmark/index.html") + hash,
      width: 560,
      height: 720
    }, function (window) {
      if (chrome.runtime.lastError || !window) {
        reject(new Error("收藏窗口打开失败"));
        return;
      }
      resolve(window);
    });
  });
}

async function openBookmarkErrorWindow (marker) {
  try {
    await openBookmarkWindow("#" + marker);
  } catch (err) {
    // 窗口创建失败时没有可用的扩展界面可展示错误。
  }
}

function isHttpPage (url) {
  try {
    let protocol = new URL(url).protocol;
    return protocol === "http:" || protocol === "https:";
  } catch (err) {
    return false;
  }
}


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

  handleSessionMessage(data.code, data.data, sender).then(sendResponse, () => sendResponse({ ok: false }));
  return true;
})

async function handleSessionMessage (code, data, sender) {
  if (code == 'setToken') {
    if (!checkTokenValid(data)) {
      return { ok: false };
    }
    await setVal("token", data);
    notifyBookmarkLoginCompleted(sender);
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

/**
 * 通知收藏窗口登录已完成，不向扩展页面暴露 token
 * @param {*} sender
 */
function notifyBookmarkLoginCompleted (sender) {
  if (!sender || !sender.tab || !Number.isInteger(sender.tab.id)) {
    return;
  }
  chrome.runtime.sendMessage({
    code: "bookmarkLoginCompleted",
    receiver: "bookmark",
    data: { tabId: sender.tab.id }
  }, function () {
    // 没有收藏窗口监听时，忽略无效接收端错误。
    void chrome.runtime.lastError;
  });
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

function setSessionVal (key, val) {
  return new Promise((resolve, reject) => {
    chrome.storage.session.set({ [key]: val }, function () {
      if (chrome.runtime.lastError) {
        reject(new Error(chrome.runtime.lastError.message));
        return;
      }
      resolve();
    })
  })
}

function removeSessionVal (key) {
  return new Promise(resolve => {
    chrome.storage.session.remove(key, function () {
      void chrome.runtime.lastError;
      resolve();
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
