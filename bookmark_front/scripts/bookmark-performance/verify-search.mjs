import assert from "node:assert/strict";
import { reactive } from "vue";
import { createBookmarkSearchCache, createBookmarkSearchIndex, searchBookmarkIndex } from "../../src/util/BookmarkSearchUtil.js";

function bookmark(bookmarkId, searchKey) {
  return { bookmarkId, type: 0, searchKey, name: `bookmark-${bookmarkId}`, url: `https://example.com/${bookmarkId}`, path: "" };
}

const titleMatch = bookmark(1, "项目标题||xiangmubiaoti||xmbt||https://example.com/project");
const pinyinMatch = bookmark(2, "另一个标题||lingyigebiaoti||lygbt||https://example.com/pinyin");
const urlMatch = bookmark(3, "第三个标题||disangebiaoti||dsgbt||https://docs.example.org/guide");
const folder = { bookmarkId: 10, type: 1, searchKey: "项目标题||xiangmubiaoti", name: "folder", path: "" };
const tree = reactive({
  "": [folder, titleMatch, pinyinMatch],
  ".10": [urlMatch],
});

assert.equal(
  searchBookmarkIndex(createBookmarkSearchIndex(tree), "项目标题")[0].bookmarkId,
  titleMatch.bookmarkId,
  "title search must keep tree order",
);
assert.equal(searchBookmarkIndex(createBookmarkSearchIndex(tree), "xiangmu")[0].bookmarkId, titleMatch.bookmarkId, "full-pinyin fragment must match");
assert.equal(searchBookmarkIndex(createBookmarkSearchIndex(tree), "xmbt")[0].bookmarkId, titleMatch.bookmarkId, "pinyin initials must match");
assert.equal(searchBookmarkIndex(createBookmarkSearchIndex(tree), "docs.example.org")[0].bookmarkId, urlMatch.bookmarkId, "URL fragment must match");
assert.equal(
  searchBookmarkIndex(createBookmarkSearchIndex(tree), "项目标题").includes(folder),
  false,
  "directories must not appear in search results",
);

const many = Array.from({ length: 15 }, (_, index) => bookmark(100 + index, `共同匹配||gongtongpipei||${index}`));
const limited = searchBookmarkIndex(createBookmarkSearchIndex(reactive({ "": many })), "共同匹配");
assert.equal(limited.length, 12, "search must stop at 12 results");
assert.deepEqual(
  limited.map((item) => item.bookmarkId),
  many.slice(0, 12).map((item) => item.bookmarkId),
  "result order must match tree order",
);

const edited = bookmark(9, "旧标题||jiubiaoti||jbt||https://old.example");
const editedTree = reactive({ "": [edited] });
const cache = createBookmarkSearchCache();
assert.equal(cache.search(editedTree, 1, "旧标题")[0].bookmarkId, edited.bookmarkId);
edited.searchKey = "新标题||xintiaoti||xt||https://new.example";
assert.deepEqual(cache.search(editedTree, 2, "旧标题"), [], "old search key must stop matching immediately after edit");
assert.equal(cache.search(editedTree, 2, "新标题")[0].bookmarkId, edited.bookmarkId, "new title must match immediately after edit");
assert.equal(cache.search(editedTree, 2, "xintiaoti")[0].bookmarkId, edited.bookmarkId, "new pinyin must match immediately after edit");
assert.equal(cache.search(editedTree, 2, "new.example")[0].bookmarkId, edited.bookmarkId, "new URL must match immediately after edit");

console.log("ticket07 search checks passed: tree order, 12 limit, directory exclusion, title/pinyin/URL, immediate edit replacement");
