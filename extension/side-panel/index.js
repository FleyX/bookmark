var statusElement = document.getElementById("status");
var loginButton = document.getElementById("login");
var retryButton = document.getElementById("retry");
var searchContainerElement = document.getElementById("search");
var searchInput = document.getElementById("search-input");
var searchResultsElement = document.getElementById("search-results");
var treeElement = document.getElementById("tree");
var latestRequestId = 0;
var sidePanelWindowId = null;
var sidePanelSearchIndex = null;
var sidePanelFolderNameMap = new Map();
var sidePanelSearchResults = [];
var selectedSearchIndex = null;
var sidePanelState = "loading";
var loginOpening = false;

chrome.windows.getCurrent(function (currentWindow) {
  if (!chrome.runtime.lastError && currentWindow && Number.isInteger(currentWindow.id)) {
    sidePanelWindowId = currentWindow.id;
  }
});

chrome.runtime.onMessage.addListener(function (data, sender) {
  if (!data || data.receiver !== "sidePanel" || data.code !== "focusSidePanelSearch"
      || !isTrustedBackgroundSender(sender) || !data.data
      || data.data.windowId !== sidePanelWindowId) {
    return;
  }
  focusSearchInput();
});

chrome.storage.onChanged.addListener(function (changes, areaName) {
  if (areaName === "local" && Object.prototype.hasOwnProperty.call(changes, "token")) {
    searchInput.value = "";
    loadBookmarks();
  }
});

loginButton.addEventListener("click", openLogin);
retryButton.addEventListener("click", loadBookmarks);

searchInput.addEventListener("input", function () {
  updateSearchResults();
});

searchInput.addEventListener("keydown", function (event) {
  if (event.isComposing || event.keyCode === 229) {
    return;
  }
  if (event.key === "ArrowDown" && sidePanelSearchResults.length > 0) {
    event.preventDefault();
    selectedSearchIndex = selectedSearchIndex === null ? 0
      : selectedSearchIndex === sidePanelSearchResults.length - 1 ? null : selectedSearchIndex + 1;
    renderSearchResults();
  } else if (event.key === "ArrowUp" && sidePanelSearchResults.length > 0) {
    event.preventDefault();
    selectedSearchIndex = selectedSearchIndex === null ? sidePanelSearchResults.length - 1
      : selectedSearchIndex === 0 ? null : selectedSearchIndex - 1;
    renderSearchResults();
  } else if (event.key === "Enter" && selectedSearchIndex !== null
      && sidePanelSearchResults[selectedSearchIndex]) {
    event.preventDefault();
    openBookmark(sidePanelSearchResults[selectedSearchIndex].url, event.ctrlKey || event.metaKey);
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

loadBookmarks();

function loadBookmarks () {
  let requestId = ++latestRequestId;
  sidePanelState = "loading";
  loginOpening = false;
  clearSearchState();
  hideRecoveryActions();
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
      showStatus("书签读取失败，请稍后重试。", "failed");
      return;
    }
    if (!response.authenticated) {
      showStatus("当前未登录，无法显示个人书签。", "unauthenticated");
      return;
    }
    if (!response.treeData || typeof response.treeData !== "object" || Array.isArray(response.treeData)) {
      showStatus("书签读取失败，请稍后重试。", "failed");
      return;
    }
    sidePanelState = "loaded";
    sidePanelSearchIndex = createSidePanelBookmarkSearchIndex(response.treeData);
    sidePanelFolderNameMap = createSidePanelFolderNameMap(response.treeData);
    searchContainerElement.hidden = false;
    renderTree(response.treeData);
    updateSearchResults();
    focusSearchInput();
  });
}

function clearSearchState () {
  sidePanelSearchIndex = null;
  sidePanelFolderNameMap = new Map();
  sidePanelSearchResults = [];
  selectedSearchIndex = null;
  searchContainerElement.hidden = true;
  searchResultsElement.hidden = true;
  searchResultsElement.replaceChildren();
  treeElement.hidden = false;
}

function showStatus (message, state) {
  sidePanelState = state;
  clearSearchState();
  hideRecoveryActions();
  statusElement.hidden = false;
  statusElement.textContent = message;
  treeElement.replaceChildren();
  loginButton.hidden = state !== "unauthenticated";
  retryButton.hidden = state !== "failed";
}

function hideRecoveryActions () {
  loginButton.hidden = true;
  loginButton.disabled = false;
  retryButton.hidden = true;
}

function openLogin () {
  if (loginOpening || sidePanelState !== "unauthenticated") {
    return;
  }
  if (!Number.isInteger(sidePanelWindowId)) {
    statusElement.textContent = "登录页面打开失败，请重试。";
    return;
  }
  let requestId = latestRequestId;
  loginOpening = true;
  loginButton.disabled = true;
  chrome.tabs.create({
    windowId: sidePanelWindowId,
    url: bookmarkHost + "/manage/sso/auth"
  }).then(function () {
    if (requestId !== latestRequestId || sidePanelState !== "unauthenticated") {
      return;
    }
    loginOpening = false;
    loginButton.disabled = false;
  }, function () {
    if (requestId !== latestRequestId || sidePanelState !== "unauthenticated") {
      return;
    }
    loginOpening = false;
    loginButton.disabled = false;
    statusElement.textContent = "登录页面打开失败，请重试。";
  });
}

function focusSearchInput () {
  if (sidePanelSearchIndex !== null) {
    searchInput.focus();
  }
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

function updateSearchResults () {
  selectedSearchIndex = null;
  if (sidePanelSearchIndex === null) {
    return;
  }
  let content = searchInput.value.toLocaleLowerCase().trim();
  if (content === "") {
    sidePanelSearchResults = [];
    searchResultsElement.hidden = true;
    searchResultsElement.replaceChildren();
    treeElement.hidden = false;
    return;
  }
  sidePanelSearchResults = searchSidePanelBookmarks(sidePanelSearchIndex, content);
  treeElement.hidden = true;
  searchResultsElement.hidden = false;
  renderSearchResults();
}

function renderSearchResults () {
  if (sidePanelSearchResults.length === 0) {
    let empty = document.createElement("p");
    empty.className = "search-empty";
    empty.textContent = "未找到匹配的书签。";
    searchResultsElement.replaceChildren(empty);
    return;
  }
  let list = document.createElement("ul");
  sidePanelSearchResults.forEach(function (bookmark, index) {
    let listItem = renderBookmark(bookmark, getBookmarkDirectory(bookmark));
    if (index === selectedSearchIndex) {
      listItem.className = "search-selected";
      listItem.setAttribute("aria-selected", "true");
    }
    list.appendChild(listItem);
  });
  searchResultsElement.replaceChildren(list);
}

function getBookmarkDirectory (bookmark) {
  let names = (bookmark.path || "")
    .split(".")
    .filter(function (id) { return id !== "" && sidePanelFolderNameMap.has(id); })
    .map(function (id) { return sidePanelFolderNameMap.get(id); });
  return names.length > 0 ? names.join(" / ") : "根目录";
}

function renderTree (treeData) {
  let rootItems = Array.isArray(treeData[""]) ? treeData[""] : [];
  if (rootItems.length === 0) {
    statusElement.hidden = false;
    statusElement.textContent = "暂无书签。";
    treeElement.replaceChildren();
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

function renderBookmark (bookmark, directory) {
  let listItem = document.createElement("li");
  let link = document.createElement("a");
  link.className = "bookmark-link";
  link.textContent = typeof bookmark.name === "string" && bookmark.name ? bookmark.name : "未命名书签";
  if (!isSafeBookmarkUrl(bookmark.url)) {
    link.setAttribute("aria-disabled", "true");
    link.title = "此链接协议不支持打开";
    listItem.appendChild(link);
  } else {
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
  }
  if (directory) {
    let directoryElement = document.createElement("span");
    directoryElement.className = "search-directory";
    directoryElement.textContent = directory;
    listItem.appendChild(directoryElement);
  }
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
