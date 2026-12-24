const SEARCH_RESULT_LIMIT = 12;

/**
 * 将响应式树中的书签和检索字段复制到平面索引，保留树遍历顺序。
 */
export function createBookmarkSearchIndex(treeData) {
  const index = [];
  const lists = Object.values(treeData);
  const folderNameMap = new Map();
  for (const list of lists) {
    for (const item of list) {
      if (item.type === 1) {
        folderNameMap.set(String(item.bookmarkId), (item.name || "").toLocaleLowerCase());
      }
    }
  }
  for (const list of lists) {
    for (const item of list) {
      if (item.type === 1) {
        continue;
      }
      const name = (item.name || "").toLocaleLowerCase();
      const namePrefix = name + "||";
      const searchKey = item.searchKey || "";
      const pinyinFields = searchKey.startsWith(namePrefix) ? searchKey.slice(namePrefix.length).split("||", 2) : [];
      const folderNames = (item.path || "")
        .split(".")
        .filter((id) => id !== "" && folderNameMap.has(id))
        .map((id) => folderNameMap.get(id));
      index.push({
        bookmark: item,
        name,
        pinyinFields,
        otherFields: [(item.url || "").toLocaleLowerCase(), ...folderNames],
      });
    }
  }
  return index;
}

function matchBookmark({ name, pinyinFields, otherFields }, terms, content) {
  let nameMatchCount = 0;
  let pinyinMatchCount = 0;
  for (const term of terms) {
    if (name.includes(term)) {
      nameMatchCount++;
    } else if (pinyinFields.some((field) => field.includes(term))) {
      pinyinMatchCount++;
    } else if (!otherFields.some((field) => field.includes(term))) {
      return null;
    }
  }
  return { exactNameMatch: name === content, nameMatchCount, pinyinMatchCount };
}

/**
 * 所有词都须匹配，按完整标题、标题词和拼音词排序，同分时保留树遍历顺序。
 */
export function searchBookmarkIndex(index, content) {
  const terms = content.trim().split(/\s+/);
  const result = [];
  for (const candidate of index) {
    const match = matchBookmark(candidate, terms, content);
    if (match) {
      result.push({ bookmark: candidate.bookmark, ...match });
    }
  }
  result.sort((a, b) => {
    if (a.exactNameMatch !== b.exactNameMatch) {
      return a.exactNameMatch ? -1 : 1;
    }
    return b.nameMatchCount - a.nameMatchCount || b.pinyinMatchCount - a.pinyinMatchCount;
  });
  return result.slice(0, SEARCH_RESULT_LIMIT).map(({ bookmark }) => bookmark);
}

/**
 * 树对象或本地变更版本变化后才重建索引。
 */
export function createBookmarkSearchCache() {
  const entries = new WeakMap();
  return {
    search(treeData, revision, content) {
      if (!treeData) {
        return [];
      }
      let entry = entries.get(treeData);
      if (entry == null || entry.revision !== revision) {
        entry = { revision, index: createBookmarkSearchIndex(treeData) };
        entries.set(treeData, entry);
      }
      return searchBookmarkIndex(entry.index, content);
    },
  };
}
