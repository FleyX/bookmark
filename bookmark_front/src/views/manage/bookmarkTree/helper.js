/**
 * 导出文件头部信息
 */
const exportFileHead = `<!DOCTYPE NETSCAPE-Bookmark-file-1>
<!-- This is an automatically generated file.
     It will be read and overwritten.
     DO NOT EDIT! -->
<META HTTP-EQUIV="Content-Type" CONTENT="text/html; charset=UTF-8">
<TITLE>Bookmarks</TITLE>
<H1>签签世界导出</H1>`;

function escapeHtml(value) {
  return value
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("\n", "&#10;")
    .replaceAll("\r", "&#13;");
}

/**
 * 使用浏览器导入器按行读取的 Netscape 书签格式，每个目录和书签各占一行。
 */
export function exportBookmarkHtml(totalMap) {
  const lines = [exportFileHead];
  const date = Math.floor(Date.now() / 1000);
  function writeList(path) {
    lines.push("<DL><p>");
    for (const item of totalMap[path] || []) {
      const name = escapeHtml(item.name);
      if (item.type === 0) {
        const icon = item.icon ? ` ICON="${escapeHtml(item.icon)}"` : "";
        lines.push(`<DT><A HREF="${escapeHtml(item.url)}" ADD_DATE="${date}"${icon}>${name}</A>`);
      } else {
        lines.push(`<DT><H3 ADD_DATE="${date}">${name}</H3>`);
        writeList(item.path + "." + item.bookmarkId);
      }
    }
    lines.push("</DL><p>");
  }
  writeList("");
  return lines.join("\n");
}
