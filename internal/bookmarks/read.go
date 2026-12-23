package bookmarks

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/FleyX/bookmark/internal/siteicons"

	"github.com/jackc/pgx/v5"
)

// Tree preserves the order used to break equal search scores in the browser.
// 1.6.0 groups sorted SQL rows with HashMap(50).computeIfAbsent. Paths are
// ASCII, buckets start at 64, and a new key goes before existing collisions.
// A regular Go map would be serialized lexicographically (.10 before .2).
type Tree map[string][]Node

func (t Tree) MarshalJSON() ([]byte, error) {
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

type Snapshot struct {
	UserID  int64 `json:"userId"`
	Version int   `json:"version"`
	Tree    Tree  `json:"treeData"`
}

type reader interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

func version(ctx context.Context, db reader, owner int64) (int, error) {
	var v int
	err := db.QueryRow(ctx, "SELECT version FROM users WHERE user_id=$1", owner).Scan(&v)
	return v, err
}

func (s Service) Version(ctx context.Context, owner int64) (int, error) {
	return version(ctx, s.db, owner)
}

func tree(ctx context.Context, db reader, owner int64) (Tree, error) {
	rows, err := db.Query(ctx, `SELECT bookmark_id,path,type,name,url,icon,sort,search_key FROM bookmark
  WHERE user_id=$1 ORDER BY path,sort,bookmark_id`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	t := make(Tree)
	for rows.Next() {
		var n Node
		if err := rows.Scan(&n.ID, &n.Path, &n.Type, &n.Name, &n.URL, &n.Icon, &n.Sort, &n.SearchKey); err != nil {
			return nil, err
		}
		n.Icon = siteicons.Display(n.Type, n.Icon)
		t[n.Path] = append(t[n.Path], n)
	}
	return t, rows.Err()
}

func (s Service) Tree(ctx context.Context, owner int64) (Tree, error) {
	return tree(ctx, s.db, owner)
}

func (s Service) Snapshot(ctx context.Context, owner int64) (Snapshot, error) {
	snap := Snapshot{UserID: owner}
	err := pgx.BeginTxFunc(ctx, s.db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var err error
		if snap.Version, err = version(ctx, tx, owner); err != nil {
			return err
		}
		snap.Tree, err = tree(ctx, tx, owner)
		return err
	})
	return snap, err
}

func (s Service) List(ctx context.Context, owner int64, path *string) ([]Node, error) {
	rows, err := s.db.Query(ctx, `SELECT bookmark_id,path,type,name,url,icon,sort FROM bookmark
 WHERE user_id=$1 AND path=$2 ORDER BY sort,bookmark_id`, owner, path)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Node, error) {
		var n Node
		err := row.Scan(&n.ID, &n.Path, &n.Type, &n.Name, &n.URL, &n.Icon, &n.Sort)
		n.Icon = siteicons.Display(n.Type, n.Icon)
		return n, err
	})
}
