import assert from "node:assert/strict";
import { reactive } from "vue";
import { createBookmarkSearchCache, createBookmarkSearchIndex, searchBookmarkIndex } from "../../src/util/BookmarkSearchUtil.js";

function bookmark(bookmarkId, name, pinyin, url = "https://example.com", path = "") {
  return { bookmarkId, type: 0, name, url, path, searchKey: `${name}||${pinyin}||${url.slice(0, 50)}` };
}

const titleMatch = bookmark(1, "项目标题", "xiangmubiaoti||xmbt");
const pinyinMatch = bookmark(2, "另一个标题", "lingyigebiaoti||lygbt");
const urlSuffix = "full-url-tail";
const urlMatch = bookmark(3, "第三个标题", "disangebiaoti||dsgbt", `https://docs.example.org/${"a".repeat(50)}/${urlSuffix}`, ".10.11");
const folder = { bookmarkId: 10, type: 1, name: "项目标题", path: "" };
const childFolder = { bookmarkId: 11, type: 1, name: "guide", path: ".10" };
const tree = reactive({
  "": [pinyinMatch, titleMatch, folder],
  ".10": [childFolder],
  ".10.11": [urlMatch],
});
const index = createBookmarkSearchIndex(tree);
const ids = (query) => searchBookmarkIndex(index, query).map((item) => item.bookmarkId);
assert.deepEqual(ids("项目标题"), [1, 3], "folder names match their bookmarks and folders never appear as results");
assert.deepEqual(ids("标题"), [2, 1, 3], "equal scores keep tree order");
assert.deepEqual(ids("xiangmu"), [1], "full-pinyin fragments match");
assert.deepEqual(ids("xmbt"), [1], "pinyin initials match");
assert.deepEqual(ids(`项目标题 guide ${urlSuffix}`), [3], "all terms can match across ancestor directories and the full URL");

const ranked = createBookmarkSearchIndex({
  "": [
    bookmark(4, "other", "other||o", "https://example.com/needle"),
    bookmark(5, "拼音", "needle||n"),
    bookmark(6, "needle title", "needletitle||nt"),
    bookmark(7, "needle", "needle||n"),
  ],
});
assert.deepEqual(
  searchBookmarkIndex(ranked, "needle").map((item) => item.bookmarkId),
  [7, 6, 5, 4],
  "exact name, partial name, pinyin and URL matches rank in that order",
);

const many = Array.from({ length: 15 }, (_, index) => bookmark(100 + index, `共同匹配 ${index}`, "gongtongpipei||gtpp"));
const limited = searchBookmarkIndex(createBookmarkSearchIndex(reactive({ "": many })), "共同匹配");
assert.equal(limited.length, 12, "search returns at most 12 results");
assert.deepEqual(
  limited.map((item) => item.bookmarkId),
  many.slice(0, 12).map((item) => item.bookmarkId),
  "equal scores keep tree order up to the limit",
);

const edited = bookmark(9, "旧标题", "jiubiaoti||jbt", "https://old.example", ".10");
const editedTree = reactive({ "": [folder], ".10": [edited] });
const cache = createBookmarkSearchCache();
assert.equal(cache.search(editedTree, 1, "旧标题 项目标题")[0].bookmarkId, edited.bookmarkId);
Object.assign(editedTree[".10"][0], bookmark(9, "新标题", "xintiaoti||xt", "https://new.example", ".10"));
editedTree[""][0].name = "新版目录";
assert.deepEqual(cache.search(editedTree, 2, "旧标题"), [], "old search key stops matching immediately after edit");
assert.equal(cache.search(editedTree, 2, "新标题")[0].bookmarkId, edited.bookmarkId);
assert.equal(cache.search(editedTree, 2, "xintiaoti")[0].bookmarkId, edited.bookmarkId);
assert.equal(cache.search(editedTree, 2, "new.example 新版目录")[0].bookmarkId, edited.bookmarkId);

console.log("Bookmark search checks passed");
