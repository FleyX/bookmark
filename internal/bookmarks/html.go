package bookmarks

import (
	"bytes"
	"encoding/base64"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html"
)

const invalidHTML Error = "书签文件不完整或格式错误，请重新从浏览器导出 HTML 文件"

func importedIcon(value string) string {
	// Only accept local favicon files or embedded raster images. In particular
	// the shared /static/ placeholder must remain eligible for icon discovery.
	if len(value) > 1<<20 {
		return ""
	}
	if strings.HasPrefix(value, "/files/public/favicon/") && path.Clean(value) == value && !strings.ContainsAny(value, "%?#\\") {
		switch strings.ToLower(path.Ext(value)) {
		case ".png", ".ico", ".jpg", ".jpeg", ".webp", ".gif":
			return value
		}
	}
	header, payload, ok := strings.Cut(value, ",")
	if !ok {
		return ""
	}
	b, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return ""
	}
	mime := http.DetectContentType(b)
	if mime == "image/x-icon" && strings.EqualFold(header, "data:image/vnd.microsoft.icon;base64") {
		return value
	}
	switch mime {
	case "image/png", "image/jpeg", "image/webp", "image/gif", "image/x-icon":
		if strings.EqualFold(header, "data:"+mime+";base64") {
			return value
		}
	}
	return ""
}

func importTime(seconds int64) int64 {
	if seconds > 9223372036854775 || seconds < -9223372036854775 {
		return time.Now().UnixMilli()
	}
	return seconds * 1000
}

// Netscape exports omit closing DT, DD and P tags. Require explicit list
// and link endings so a truncated upload cannot silently import a prefix.
func readHTML(data []byte) ([]*entry, error) {
	if !utf8.Valid(data) {
		return nil, Error("请使用 UTF-8 编码的书签文件")
	}
	z := html.NewTokenizer(bytes.NewReader(data))
	var root entry
	var stack []*entry
	var current *entry
	var title strings.Builder
	var tag string
	expectItem := false
	seenRoot := false
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			if z.Err() != io.EOF || len(stack) != 0 || len(root.children) == 0 || current != nil || expectItem {
				return nil, invalidHTML
			}
			return root.children, nil
		}
		if kind == html.TextToken {
			if tag != "" {
				title.Write(z.Text())
			}
			continue
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken && kind != html.EndTagToken {
			continue
		}
		t := z.Token()
		if kind == html.EndTagToken {
			switch t.Data {
			case "a", "h3":
				if tag != t.Data {
					return nil, invalidHTML
				}
				current.name = title.String()
				title.Reset()
				if utf8.RuneCountInString(current.name) > 2000 {
					return nil, Error("书签名称超过 2000 个字符")
				}
				if tag == "a" {
					current = nil
				}
				tag = ""
			case "dl":
				if len(stack) == 0 || current != nil || expectItem {
					return nil, invalidHTML
				}
				stack = stack[:len(stack)-1]
			}
			continue
		}
		switch t.Data {
		case "dl":
			if !seenRoot {
				seenRoot = true
				stack = append(stack, &root)
			} else {
				if current == nil || tag != "" || len(stack) > 250 {
					return nil, invalidHTML
				}
				stack = append(stack, current)
				current = nil
			}
		case "dt":
			if len(stack) == 0 || expectItem || current != nil {
				return nil, invalidHTML
			}
			expectItem = true
		case "p", "dd":
			if expectItem {
				return nil, invalidHTML
			}
		case "hr":
			expectItem = false
		case "a", "h3":
			if !expectItem {
				return nil, invalidHTML
			}
			expectItem = false
			tag = t.Data
			current = &entry{added: time.Now().UnixMilli()}
			for _, attr := range t.Attr {
				switch attr.Key {
				case "href":
					current.url = attr.Val
				case "icon":
					current.icon = importedIcon(attr.Val)
				case "add_date":
					if n, err := strconv.ParseInt(attr.Val, 10, 64); err == nil {
						current.added = importTime(n)
					}
				}
			}
			if tag == "h3" {
				current.kind = 1
				current.url, current.icon = "", ""
			} else if strings.TrimSpace(current.url) == "" {
				return nil, invalidHTML
			}
			parent := stack[len(stack)-1]
			parent.children = append(parent.children, current)
		default:
			if expectItem || (len(stack) > 0 && tag == "") {
				return nil, invalidHTML
			}
		}
	}
}
