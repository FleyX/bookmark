var SIDE_PANEL_SEARCH_RESULT_LIMIT = 12;

/**
 * 与 Web 端一致，按 Object.values 和数组原顺序建立整棵树的搜索索引。
 */
function createSidePanelBookmarkSearchIndex (treeData) {
  let index = [];
  let lists = Object.values(treeData);
  let folderNameMap = new Map();
  lists.forEach(function (list) {
    list.forEach(function (item) {
      if (item.type === 1) {
        folderNameMap.set(String(item.bookmarkId), (item.name || "").toLocaleLowerCase());
      }
    });
  });
  lists.forEach(function (list) {
    list.forEach(function (item) {
      if (item.type === 1) {
        return;
      }
      let name = (item.name || "").toLocaleLowerCase();
      let namePrefix = name + "||";
      let searchKey = item.searchKey || "";
      let pinyinFields = searchKey.startsWith(namePrefix) ? searchKey.slice(namePrefix.length).split("||", 2) : [];
      let folderNames = (item.path || "")
        .split(".")
        .filter(function (id) { return id !== "" && folderNameMap.has(id); })
        .map(function (id) { return folderNameMap.get(id); });
      index.push({
        bookmark: item,
        name: name,
        pinyinFields: pinyinFields,
        otherFields: [(item.url || "").toLocaleLowerCase()].concat(folderNames)
      });
    });
  });
  return index;
}

function matchSidePanelBookmark (candidate, terms, content) {
  let nameMatchCount = 0;
  let pinyinMatchCount = 0;
  for (let term of terms) {
    if (candidate.name.includes(term)) {
      nameMatchCount++;
    } else if (candidate.pinyinFields.some(function (field) { return field.includes(term); })) {
      pinyinMatchCount++;
    } else if (!candidate.otherFields.some(function (field) { return field.includes(term); })) {
      return null;
    }
  }
  return { exactNameMatch: candidate.name === content, nameMatchCount: nameMatchCount, pinyinMatchCount: pinyinMatchCount };
}

/**
 * 所有词都须匹配，排序规则及数量上限与 Web 端一致。
 */
function searchSidePanelBookmarks (index, content) {
  let terms = content.trim().split(/\s+/);
  let result = [];
  index.forEach(function (candidate) {
    let match = matchSidePanelBookmark(candidate, terms, content);
    if (match) {
      result.push({
        bookmark: candidate.bookmark,
        exactNameMatch: match.exactNameMatch,
        nameMatchCount: match.nameMatchCount,
        pinyinMatchCount: match.pinyinMatchCount
      });
    }
  });
  result.sort(function (a, b) {
    if (a.exactNameMatch !== b.exactNameMatch) {
      return a.exactNameMatch ? -1 : 1;
    }
    return b.nameMatchCount - a.nameMatchCount || b.pinyinMatchCount - a.pinyinMatchCount;
  });
  return result.slice(0, SIDE_PANEL_SEARCH_RESULT_LIMIT).map(function (entry) { return entry.bookmark; });
}

function createSidePanelFolderNameMap (treeData) {
  let folderNameMap = new Map();
  Object.values(treeData).forEach(function (list) {
    list.forEach(function (item) {
      if (item.type === 1) {
        folderNameMap.set(String(item.bookmarkId), item.name || "");
      }
    });
  });
  return folderNameMap;
}
