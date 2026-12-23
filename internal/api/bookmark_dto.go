package api

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"

	"github.com/FleyX/bookmark/internal/bookmarks/service"
)

type bookmarkNode struct {
	ID         int64          `json:"bookmarkId"`
	Type       int            `json:"type"`
	UserID     *int64         `json:"userId"`
	Path       string         `json:"path"`
	Name       string         `json:"name"`
	URL        string         `json:"url"`
	Icon       string         `json:"icon"`
	IconURL    *string        `json:"iconUrl"`
	Sort       int64          `json:"sort"`
	SearchKey  string         `json:"searchKey"`
	AddTime    *int64         `json:"addTime,string"`
	CreateTime *int64         `json:"createTime,string"`
	VisitNum   int            `json:"visitNum"`
	Children   []bookmarkNode `json:"children"`
}

type bookmarkEdit struct {
	ID        int64  `json:"bookmarkId"`
	Name      string `json:"name"`
	URL       string `json:"url"`
	Icon      string `json:"icon"`
	SearchKey string `json:"searchKey"`
}

type bookmarkInput struct {
	BookmarkID               int64
	Type                     *int
	Path, Name, URL, IconURL *string
	Icon                     string
}

type bookmarkMove struct {
	BookmarkID             int64
	SourcePath, TargetPath *string
	Sort                   int32
}

type bookmarkDeletion struct {
	PathList       []string
	BookmarkIDList []int64
}

// bookmarkTree preserves the order used to break equal search scores in the browser.
// 1.6.0 groups sorted SQL rows with HashMap(50).computeIfAbsent. Paths are
// ASCII, buckets start at 64, and a new key goes before existing collisions.
// A regular Go map would be serialized lexicographically (.10 before .2).
type bookmarkTree map[string][]bookmarkNode

func (t bookmarkTree) MarshalJSON() ([]byte, error) {
	type entry struct {
		path string
		hash uint32
	}
	paths := make([]entry, 0, len(t))
	last := ""
	for path := range t {
		last = max(last, path)
		var hash uint32
		for i := 0; i < len(path); i++ {
			hash = 31*hash + uint32(path[i])
		}
		paths = append(paths, entry{path, hash ^ (hash >> 16)})
	}
	// computeIfAbsent checks the load factor before processing each SQL row.
	size := 64
	keysBeforeLastRow := len(t)
	if len(t[last]) == 1 {
		keysBeforeLastRow--
	}
	for keysBeforeLastRow > size*3/4 {
		size *= 2
	}
	mask := uint32(size - 1)
	slices.SortFunc(paths, func(a, b entry) int {
		if diff := int(a.hash&mask) - int(b.hash&mask); diff != 0 {
			return diff
		}
		return strings.Compare(b.path, a.path)
	})
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, item := range paths {
		path := item.path
		if i > 0 {
			buf.WriteByte(',')
		}
		key, _ := json.Marshal(path)
		buf.Write(key)
		buf.WriteByte(':')
		nodes, err := json.Marshal(t[path])
		if err != nil {
			return nil, err
		}
		buf.Write(nodes)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

type bookmarkSnapshot struct {
	UserID  int64        `json:"userId"`
	Version int          `json:"version"`
	Tree    bookmarkTree `json:"treeData"`
}

type bookmarkPin struct {
	ID         int64 `json:"id"`
	Owner      int64 `json:"userId"`
	BookmarkID int64 `json:"bookmarkId"`
	Sort       int64 `json:"sort"`
	Created    int64 `json:"createDate,string"`
}

type bookmarkHomeItem struct {
	ID         *int64 `json:"id"`
	BookmarkID int64  `json:"bookmarkId"`
	Name       string `json:"name"`
	URL        string `json:"url"`
	Icon       string `json:"icon"`
}

// The Java projection only populates four fields. In particular, type, path
// and sort are null and the count is used for ordering only.
type bookmarkPopularItem struct {
	bookmarkNode
	Type *int    `json:"type"`
	Path *string `json:"path"`
	Sort *int64  `json:"sort"`
}

func nodeResponse(n service.Node) bookmarkNode {
	return bookmarkNode{
		ID: n.ID, Type: n.Type, UserID: n.UserID, Path: n.Path, Name: n.Name, URL: n.URL,
		Icon: n.Icon, IconURL: n.IconURL, Sort: n.Sort, SearchKey: n.SearchKey,
		AddTime: n.AddTime, CreateTime: n.CreateTime,
	}
}

func nodeList(nodes []service.Node) []bookmarkNode {
	result := make([]bookmarkNode, len(nodes))
	for i, n := range nodes {
		result[i] = nodeResponse(n)
	}
	return result
}

func treeResponse(tree service.Tree) bookmarkTree {
	result := make(bookmarkTree, len(tree))
	for path, nodes := range tree {
		result[path] = nodeList(nodes)
	}
	return result
}

func homeResponse(items []service.HomeItem, err error) (any, error) {
	result := make([]bookmarkHomeItem, len(items))
	for i, item := range items {
		result[i] = bookmarkHomeItem(item)
	}
	return result, err
}
