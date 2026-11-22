var statusElement = document.getElementById("status");
var treeElement = document.getElementById("tree");
var latestRequestId = 0;
var sidePanelWindowId = null;

chrome.windows.getCurrent(function (currentWindow) {
  if (!chrome.runtime.lastError && currentWindow && Number.isInteger(currentWindow.id)) {
    sidePanelWindowId = currentWindow.id;
  }
});

loadBookmarks();

chrome.storage.onChanged.addListener(function (changes, areaName) {
  if (areaName === "local" && Object.prototype.hasOwnProperty.call(changes, "token")) {
    loadBookmarks();
  }
});

document.addEventListener("keydown", function (event) {
  if (event.key !== "Escape" || event.isComposing || !Number.isInteger(sidePanelWindowId)
      || !chrome.sidePanel || typeof chrome.sidePanel.close !== "function") {
    return;
  }
  event.preventDefault();
  chrome.sidePanel.close({ windowId: sidePanelWindowId }).catch(function () {});
});

function loadBookmarks () {
  let requestId = ++latestRequestId;
  statusElement.hidden = false;
  statusElement.textContent = "正在加载书签...";
  treeElement.replaceChildren();
  chrome.runtime.sendMessage({
    code: "getSidePanelBookmarks",
    data: null,
    receiver: "background"
  }, function (response) {
    let requestFailed = Boolean(chrome.runtime.lastError);
    if (requestId !== latestRequestId) {
      return;
    }
    if (requestFailed || !response || !response.ok) {
      showStatus("书签读取失败，请稍后重试。");
      return;
    }
    if (!response.authenticated) {
      showStatus("当前未登录，无法显示个人书签。");
      return;
    }
    if (!response.treeData || typeof response.treeData !== "object" || Array.isArray(response.treeData)) {
      showStatus("书签读取失败，请稍后重试。");
      return;
    }
    renderTree(response.treeData);
  });
}

function showStatus (message) {
  statusElement.hidden = false;
  statusElement.textContent = message;
  treeElement.replaceChildren();
}

function renderTree (treeData) {
  let rootItems = Array.isArray(treeData[""]) ? treeData[""] : [];
  if (rootItems.length === 0) {
    showStatus("暂无书签。");
    return;
  }
  let visited = new Set([""]);
  let rootList = renderItems(treeData, "", rootItems, visited);
  treeElement.replaceChildren(rootList);
  statusElement.hidden = true;
  statusElement.textContent = "";
}

function renderItems (treeData, parentPath, items, visited) {
  let list = document.createElement("ul");
  items.forEach(function (item) {
    if (!item || (item.type !== 0 && item.type !== 1)) {
      return;
    }
    if (item.type === 1) {
      if (!Number.isInteger(item.bookmarkId)) {
        return;
      }
      let path = parentPath + "." + item.bookmarkId;
      if (visited.has(path)) {
        return;
      }
      visited.add(path);
      let listItem = document.createElement("li");
      let details = document.createElement("details");
      let summary = document.createElement("summary");
      summary.textContent = typeof item.name === "string" && item.name ? item.name : "未命名目录";
      details.appendChild(summary);
      let children = Array.isArray(treeData[path]) ? treeData[path] : [];
      details.appendChild(renderItems(treeData, path, children, visited));
      listItem.appendChild(details);
      list.appendChild(listItem);
      return;
    }
    list.appendChild(renderBookmark(item));
  });
  return list;
}

function renderBookmark (bookmark) {
  let listItem = document.createElement("li");
  let link = document.createElement("a");
  link.textContent = typeof bookmark.name === "string" && bookmark.name ? bookmark.name : "未命名书签";
  if (!isSafeBookmarkUrl(bookmark.url)) {
    link.setAttribute("aria-disabled", "true");
    link.title = "此链接协议不支持打开";
    listItem.appendChild(link);
    return listItem;
  }
  link.href = bookmark.url;
  link.addEventListener("click", function (event) {
    event.preventDefault();
    openBookmark(bookmark.url, event.ctrlKey || event.metaKey);
  });
  link.addEventListener("auxclick", function (event) {
    if (event.button !== 1) {
      return;
    }
    event.preventDefault();
    openBookmark(bookmark.url, true);
  });
  // Enter 和 Ctrl/⌘+Enter 沿用链接原生 click 事件，避免键盘与点击重复打开。
  listItem.appendChild(link);
  return listItem;
}

function isSafeBookmarkUrl (url) {
  try {
    let protocol = new URL(url).protocol;
    return protocol === "http:" || protocol === "https:";
  } catch (err) {
    return false;
  }
}

function openBookmark (url, newTab) {
  if (!isSafeBookmarkUrl(url) || !Number.isInteger(sidePanelWindowId)) {
    return;
  }
  if (newTab) {
    chrome.tabs.create({ windowId: sidePanelWindowId, url: url }).catch(function () {});
    return;
  }
  chrome.tabs.query({ active: true, windowId: sidePanelWindowId }, function (tabs) {
    if (chrome.runtime.lastError || !Array.isArray(tabs) || !tabs[0] || !Number.isInteger(tabs[0].id)) {
      return;
    }
    chrome.tabs.update(tabs[0].id, { url: url }).catch(function () {});
  });
}
