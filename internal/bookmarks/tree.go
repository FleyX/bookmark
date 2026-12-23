// Package bookmarks stores each user's tree as paths of stable folder IDs.
package bookmarks

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/FleyX/bookmark/internal/apperr"
	"github.com/FleyX/bookmark/internal/postgres"
	"github.com/FleyX/bookmark/internal/siteicons"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	db     *pgxpool.Pool
	within func(context.Context, func(pgx.Tx) error) error
}

func NewService(db *pgxpool.Pool) *Service {
	// The legacy tree and sync operations still take pgx.Tx directly.
	return &Service{db: db, within: postgres.NewTransaction(db, func(tx pgx.Tx) pgx.Tx { return tx })}
}

type Node struct {
	ID         int64   `json:"bookmarkId"`
	Type       int     `json:"type"`
	UserID     *int64  `json:"userId"`
	Path       string  `json:"path"`
	Name       string  `json:"name"`
	URL        string  `json:"url"`
	Icon       string  `json:"icon"`
	IconURL    *string `json:"iconUrl"`
	Sort       int64   `json:"sort"`
	SearchKey  string  `json:"searchKey"`
	AddTime    *int64  `json:"addTime,string"`
	CreateTime *int64  `json:"createTime,string"`
	VisitNum   int     `json:"visitNum"`
	Children   []Node  `json:"children"`
}

type Edit struct {
	ID        int64  `json:"bookmarkId"`
	Name      string `json:"name"`
	URL       string `json:"url"`
	Icon      string `json:"icon"`
	SearchKey string `json:"searchKey"`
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

type Error = apperr.Rule

const (
	staleNode      Error = "书签已变更，请刷新后重试"
	staleFolder    Error = "目录已变更，请刷新后重试"
	invalidPath    Error = "目录路径无效"
	invalidRequest Error = "服务器异常"
)

// Mutate serializes all writers for one owner, including appends to empty
// folders. Acquire the owner lock before reading any nodes. Related writes
// (e.g. import or sync) can participate in this transaction and version.
func (s Service) Mutate(ctx context.Context, owner int64, change func(pgx.Tx) error) error {
	return s.withOwner(ctx, owner, func(tx pgx.Tx) error {
		if err := change(tx); err != nil {
			return err
		}
		return bumpVersion(ctx, tx, owner)
	})
}

func bumpVersion(ctx context.Context, tx pgx.Tx, owner int64) error {
	_, err := tx.Exec(ctx, "UPDATE users SET version=version+1 WHERE user_id=$1", owner)
	return err
}

func (s Service) withOwner(ctx context.Context, owner int64, change func(pgx.Tx) error) error {
	return s.within(ctx, func(tx pgx.Tx) error {
		var version int
		if err := tx.QueryRow(ctx, "SELECT version FROM users WHERE user_id=$1 AND status=1 FOR UPDATE", owner).Scan(&version); err != nil {
			return err
		}
		return change(tx)
	})
}

var folderPath = regexp.MustCompile(`^(\.[1-9][0-9]*)+$`)

func requireFolder(ctx context.Context, tx pgx.Tx, owner int64, path *string) (int64, error) {
	if path == nil || !folderPath.MatchString(*path) {
		return 0, invalidPath
	}
	pos := strings.LastIndexByte(*path, '.')
	id, err := strconv.ParseInt((*path)[pos+1:], 10, 32)
	if err != nil {
		return 0, invalidPath
	}
	var found bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM bookmark WHERE user_id=$1 AND bookmark_id=$2 AND type=1 AND path=$3)`, owner, id, (*path)[:pos]).Scan(&found)
	if err != nil {
		return 0, err
	}
	if !found {
		return 0, staleFolder
	}
	return id, nil
}

func nextSort(ctx context.Context, tx pgx.Tx, owner int64, path string) (int64, error) {
	var sort int64
	err := tx.QueryRow(ctx, `SELECT COALESCE(max(sort),0)+1 FROM bookmark WHERE user_id=$1 AND path=$2`, owner, path).Scan(&sort)
	return sort, err
}

// Match the 1.6.0 varchar(2000) and TEXT limits before transliterating.
func fitsBookmark(name, url string) bool {
	return utf8.RuneCountInString(name) <= 2000 && len(url) <= 65535
}

func (s Service) Add(ctx context.Context, owner int64, in Input) (Node, error) {
	var n Node
	var icon string
	if in.Type != nil && *in.Type == 0 {
		icon = siteicons.Inline(in.Icon)
	}
	err := s.Mutate(ctx, owner, func(tx pgx.Tx) error {
		if in.Path == nil || *in.Path != "" {
			if _, err := requireFolder(ctx, tx, owner, in.Path); err != nil {
				return err
			}
		}
		if in.Name == nil || in.Type == nil || in.URL == nil || !fitsBookmark(*in.Name, *in.URL) {
			return invalidRequest
		}
		sort, err := nextSort(ctx, tx, owner, *in.Path)
		if err != nil {
			return err
		}
		now := time.Now().UnixMilli()
		n = Node{Type: *in.Type, UserID: &owner, Path: *in.Path, Name: *in.Name, URL: *in.URL, IconURL: in.IconURL, Icon: icon,
			Sort: sort, SearchKey: SearchKey(*in.Name, *in.URL), AddTime: &now, CreateTime: &now}
		return tx.QueryRow(ctx, `INSERT INTO bookmark(user_id,path,type,name,url,sort,search_key,add_time,create_time,icon)
   VALUES($1,$2,$3,$4,$5,$6,$7,$8,$8,$9) RETURNING bookmark_id`, owner, n.Path, n.Type, n.Name, n.URL, n.Sort, n.SearchKey, now, icon).Scan(&n.ID)
	})
	n.Icon = siteicons.Display(n.Type, n.Icon)
	return n, err
}

func (s Service) Update(ctx context.Context, owner int64, in Input) (Edit, error) {
	n := Edit{ID: in.BookmarkID}
	err := s.Mutate(ctx, owner, func(tx pgx.Tx) error {
		var kind int
		err := tx.QueryRow(ctx, `SELECT type,name,url,icon FROM bookmark WHERE user_id=$1 AND bookmark_id=$2`, owner, n.ID).Scan(&kind, &n.Name, &n.URL, &n.Icon)
		if errors.Is(err, pgx.ErrNoRows) {
			return staleNode
		}
		if err != nil {
			return err
		}
		if in.Type == nil || *in.Type != kind {
			return staleNode
		}
		if in.Name != nil {
			n.Name = *in.Name
		}
		if in.URL != nil && *in.URL != n.URL {
			n.URL = *in.URL
			n.Icon = ""
		}
		if !fitsBookmark(n.Name, n.URL) {
			return invalidRequest
		}
		// Java clears the folder key on edit. Clients index folder names directly.
		if kind == 0 {
			n.SearchKey = SearchKey(n.Name, n.URL)
		}
		_, err = tx.Exec(ctx, `UPDATE bookmark SET name=$3,url=$4,icon=$5,search_key=$6 WHERE user_id=$1 AND bookmark_id=$2`, owner, n.ID, n.Name, n.URL, n.Icon, n.SearchKey)
		n.Icon = siteicons.Display(kind, n.Icon)
		return err
	})
	return n, err
}

func (s Service) Move(ctx context.Context, owner int64, m Move) error {
	return s.Mutate(ctx, owner, func(tx pgx.Tx) error {
		var path string
		var kind int
		err := tx.QueryRow(ctx, "SELECT path,type FROM bookmark WHERE user_id=$1 AND bookmark_id=$2", owner, m.BookmarkID).Scan(&path, &kind)
		if errors.Is(err, pgx.ErrNoRows) {
			return staleNode
		}
		if err != nil {
			return err
		}
		if m.SourcePath == nil || path != *m.SourcePath {
			return staleNode
		}
		suffix := "." + strconv.FormatInt(m.BookmarkID, 10)
		source := path + suffix
		if m.TargetPath == nil || *m.TargetPath != "" {
			if _, err := requireFolder(ctx, tx, owner, m.TargetPath); err != nil {
				return err
			}
			if *m.TargetPath == source || strings.HasPrefix(*m.TargetPath, source+".") {
				return Error("不能移动到自身或子目录")
			}
		}
		target := *m.TargetPath
		// The web client supplies the original sort value, not a zero-based index.
		sort := int64(m.Sort)
		switch {
		case sort == -1:
			sort, err = nextSort(ctx, tx, owner, target)
		case sort >= 0:
			_, err = tx.Exec(ctx, `UPDATE bookmark SET sort=sort+1 WHERE user_id=$1 AND path=$2 AND sort>=$3`, owner, target, sort)
		default:
			return Error("排序位置无效")
		}
		if err != nil {
			return err
		}
		if kind == 1 && target != path {
			_, err = tx.Exec(ctx, `UPDATE bookmark SET path=$3 || substr(path,length($2)+1)
    WHERE user_id=$1 AND (path=$2 OR path LIKE $2 || '.%')`, owner, source, target+suffix)
			if err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `UPDATE bookmark SET path=$3,sort=$4 WHERE user_id=$1 AND bookmark_id=$2`, owner, m.BookmarkID, target, sort)
		if err != nil || path == target {
			return err
		}
		return pruneMovedMappings(ctx, tx, owner, m.BookmarkID, target+suffix)
	})
}

func (s Service) Delete(ctx context.Context, owner int64, d Deletion) error {
	if d.PathList == nil || d.BookmarkIDList == nil {
		return invalidRequest
	}
	return s.Mutate(ctx, owner, func(tx pgx.Tx) error {
		if len(d.BookmarkIDList) > 0 {
			var valid bool
			err := tx.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM unnest($2::bigint[]) AS ids(id)
    WHERE NOT EXISTS(SELECT FROM bookmark WHERE user_id=$1 AND bookmark_id=id AND type=0))`, owner, d.BookmarkIDList).Scan(&valid)
			if err != nil {
				return err
			}
			if !valid {
				return staleNode
			}
		}
		ids := d.BookmarkIDList
		prefixes := make([]string, 0, len(d.PathList))
		for _, path := range d.PathList {
			id, err := requireFolder(ctx, tx, owner, &path)
			if err != nil {
				return err
			}
			ids = append(ids, id)
			prefixes = append(prefixes, path+".%")
		}
		_, err := tx.Exec(ctx, `DELETE FROM bookmark WHERE user_id=$1 AND
   (bookmark_id=ANY($2) OR path=ANY($3) OR path LIKE ANY($4))`, owner, ids, d.PathList, prefixes)
		return err
	})
}
