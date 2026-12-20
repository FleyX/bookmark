package com.fanxb.bookmark.business.bookmark.service.impl;

import com.fanxb.bookmark.common.entity.po.Bookmark;
import com.fanxb.bookmark.common.exception.CustomException;
import org.jsoup.Jsoup;
import org.jsoup.nodes.Document;
import org.jsoup.nodes.Element;
import org.jsoup.parser.Parser;
import org.jsoup.select.Elements;

import java.nio.ByteBuffer;
import java.nio.charset.CharacterCodingException;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;

/**
 * 读取浏览器导出的 Netscape 书签文件。先校验完整棵树，避免把 HTML 自动补全的残缺文件当作成功。
 *
 * @author Codex
 */
final class BookmarkHtmlReader {
    private static final String INVALID_FILE = "书签文件不完整或格式错误，请重新从浏览器导出 HTML 文件";
    private int entries;
    private int separators;

    List<Bookmark> read(int userId, byte[] bytes) {
        String html;
        try {
            html = StandardCharsets.UTF_8.newDecoder().decode(ByteBuffer.wrap(bytes)).toString();
        } catch (CharacterCodingException ex) {
            throw new CustomException("请使用 UTF-8 编码的书签文件");
        }
        Document doc = Jsoup.parse(html, "", Parser.htmlParser().setTrackPosition(true));
        Elements roots = doc.select("body > dl");
        if (roots.size() != 1) {
            throw new CustomException(INVALID_FILE);
        }
        List<Bookmark> nodes = readList(userId, roots.first(), 0);
        if (nodes.isEmpty() || entries + separators != doc.select("dt").size() || entries != doc.select("a,h3").size()) {
            throw new CustomException(INVALID_FILE);
        }
        return nodes;
    }

    private List<Bookmark> readList(int userId, Element list, int depth) {
        // path 列上限为 500，每层至少占用一个点和一位数字。
        if (list == null || !list.endSourceRange().isTracked() || depth > 250) {
            throw new CustomException(INVALID_FILE);
        }
        List<Bookmark> nodes = new ArrayList<>();
        for (Element entry : list.children()) {
            if (entry.is("p,dd,hr")) {
                continue;
            }
            if (!entry.is("dt") || entry.childrenSize() == 0) {
                throw new CustomException(INVALID_FILE);
            }
            Element item = entry.child(0);
            if (item.is("hr")) {
                separators++;
                continue;
            }
            String name = item.wholeText();
            if (name.codePointCount(0, name.length()) > 2000) {
                throw new CustomException("书签名称超过 2000 个字符");
            }
            long addTime = addTime(item);
            Bookmark node;
            if (item.is("a") && item.endSourceRange().isTracked() && !item.attr("href").isBlank()) {
                node = new Bookmark(userId, "", name, item.attr("href"), "", addTime, 0);
            } else if (item.is("h3")) {
                node = new Bookmark(userId, "", name, addTime, 0);
                Element children = item.nextElementSibling();
                // Firefox 的文件夹描述会使 DL 成为同级 DD 的子节点。
                Element description = entry.nextElementSibling();
                if (children == null && description != null && description.is("dd")) {
                    children = description.selectFirst("> dl");
                }
                if (children == null || !children.is("dl")) {
                    throw new CustomException(INVALID_FILE);
                }
                node.setChildren(readList(userId, children, depth + 1));
            } else {
                throw new CustomException(INVALID_FILE);
            }
            // 构造函数按 UTF-16 长度截断，保留完整的非 BMP 字符。
            node.setName(name);
            nodes.add(node);
            entries++;
        }
        return nodes;
    }

    private long addTime(Element item) {
        try {
            return Math.multiplyExact(Long.parseLong(item.attr("add_date")), 1000L);
        } catch (NumberFormatException | ArithmeticException ignored) {
            return System.currentTimeMillis();
        }
    }
}
