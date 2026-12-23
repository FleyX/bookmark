// Package domain defines bookmark rules for paths made of stable folder IDs.
package domain

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/FleyX/bookmark/internal/apperr"
)

const (
	StaleNode      apperr.Rule = "书签已变更，请刷新后重试"
	StaleFolder    apperr.Rule = "目录已变更，请刷新后重试"
	InvalidPath    apperr.Rule = "目录路径无效"
	InvalidRequest apperr.Rule = "服务器异常"
)

type Node struct {
	ID                    int64
	Type                  int
	UserID                *int64
	Path, Name, URL, Icon string
	IconURL               *string
	Sort                  int64
	SearchKey             string
	AddTime, CreateTime   *int64
}

type Edit struct {
	ID                         int64
	Name, URL, Icon, SearchKey string
}

type Input struct {
	BookmarkID               int64
	Type                     *int
	Path, Name, URL, IconURL *string
	Icon                     string
}

type Move struct {
	BookmarkID             int64
	SourcePath, TargetPath *string
	Sort                   int32
}

type Deletion struct {
	PathList       []string
	BookmarkIDList []int64
}

var folderPath = regexp.MustCompile(`^(\.[1-9][0-9]*)+$`)

func FolderID(path *string) (int64, error) {
	if path == nil || !folderPath.MatchString(*path) {
		return 0, InvalidPath
	}
	id, err := strconv.ParseInt((*path)[strings.LastIndexByte(*path, '.')+1:], 10, 32)
	if err != nil {
		return 0, InvalidPath
	}
	return id, nil
}

func (n Node) FullPath() string { return n.Path + "." + strconv.FormatInt(n.ID, 10) }

func CheckFolder(n *Node, path string) error {
	if n == nil || n.Type != 1 || n.FullPath() != path {
		return StaleFolder
	}
	return nil
}

// Match the 1.6.0 varchar(2000) and TEXT limits before transliterating.
func FitsBookmark(name, url string) bool {
	return utf8.RuneCountInString(name) <= 2000 && len(url) <= 65535
}

func (in Input) Apply(n *Node) (Edit, error) {
	if n == nil || in.Type == nil || *in.Type != n.Type {
		return Edit{}, StaleNode
	}
	e := Edit{ID: n.ID, Name: n.Name, URL: n.URL, Icon: n.Icon}
	if in.Name != nil {
		e.Name = *in.Name
	}
	if in.URL != nil && *in.URL != e.URL {
		e.URL = *in.URL
		e.Icon = ""
	}
	if !FitsBookmark(e.Name, e.URL) {
		return Edit{}, InvalidRequest
	}
	return e, nil
}

func (m Move) CheckSource(n *Node) error {
	if n == nil || m.SourcePath == nil || n.Path != *m.SourcePath || n.ID != m.BookmarkID {
		return StaleNode
	}
	return nil
}

type MovePlan struct {
	Source, Destination      string
	MoveSubtree, PathChanged bool
	Append                   bool
	Sort                     int64
}

// Plan uses the original sort value supplied by the web client. Only -1
// appends, all other valid values make a gap at that sort, even within a folder.
func (m Move) Plan(n Node) (MovePlan, error) {
	if m.TargetPath == nil {
		return MovePlan{}, InvalidPath
	}
	target := *m.TargetPath
	source := n.FullPath()
	if target == source || strings.HasPrefix(target, source+".") {
		return MovePlan{}, apperr.Rule("不能移动到自身或子目录")
	}
	if m.Sort < -1 {
		return MovePlan{}, apperr.Rule("排序位置无效")
	}
	changed := n.Path != target
	n.Path = target
	return MovePlan{
		Source: source, Destination: n.FullPath(),
		MoveSubtree: changed && n.Type == 1, PathChanged: changed,
		Append: m.Sort == -1, Sort: int64(m.Sort),
	}, nil
}
