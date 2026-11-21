const SEARCH_RESULT_LIMIT = 12;

/**
 * 将响应式树中的检索键复制成平面候选清单。顺序与树遍历顺序一致，
 * 搜索时不再重复访问每个 Vue 响应式节点。
 */
export function createBookmarkSearchIndex(treeData) {
  const index = [];
  const arrays = Object.values(treeData);
  for (let outerIndex = 0; outerIndex < arrays.length; outerIndex += 1) {
    const list = arrays[outerIndex];
    for (let innerIndex = 0; innerIndex < list.length; innerIndex += 1) {
      const item = list[innerIndex];
      if (item.type === 1) {
        continue;
      }
      index.push({
        bookmark: item,
        searchKey: item.searchKey ?? "",
      });
    }
  }
  return index;
}

/**
 * 保持原有树顺序、12 条上限和标题/拼音/URL 的 searchKey 语义。
 */
export function searchBookmarkIndex(index, content) {
  const result = [];
  for (let itemIndex = 0; itemIndex < index.length; itemIndex += 1) {
    const candidate = index[itemIndex];
    if (candidate.searchKey.indexOf(content) > -1) {
      result.push(candidate.bookmark);
      if (result.length >= SEARCH_RESULT_LIMIT) {
        return result;
      }
    }
  }
  return result;
}

/**
 * 树对象或本地变更版本变化后才重建候选清单，其余输入复用已复制的检索键。
 */
export function createBookmarkSearchCache() {
  const entries = new WeakMap();
  return {
    search(treeData, revision, content) {
      let entry = entries.get(treeData);
      if (entry == null || entry.revision !== revision) {
        entry = { revision, index: createBookmarkSearchIndex(treeData) };
        entries.set(treeData, entry);
      }
      return searchBookmarkIndex(entry.index, content);
    },
  };
}
