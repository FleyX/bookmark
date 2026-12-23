// Package repository maps bookmark data using a pool or the caller's transaction.
package repository

import (
	"context"
	"errors"

	"github.com/FleyX/bookmark/internal/bookmarks/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type DB interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	CopyFrom(context.Context, pgx.Identifier, []string, pgx.CopyFromSource) (int64, error)
}

type Store struct{ db DB }

func New(db DB) Store { return Store{db: db} }

func (s Store) LockOwner(ctx context.Context, owner int64) error {
	var version int
	return s.db.QueryRow(ctx, "SELECT version FROM users WHERE user_id=$1 AND status=1 FOR UPDATE", owner).Scan(&version)
}

func (s Store) BumpVersion(ctx context.Context, owner int64) error {
	_, err := s.db.Exec(ctx, "UPDATE users SET version=version+1 WHERE user_id=$1", owner)
	return err
}

func (s Store) Find(ctx context.Context, owner, id int64) (*domain.Node, error) {
	n := domain.Node{ID: id}
	err := s.db.QueryRow(ctx, `SELECT path,type,name,url,icon FROM bookmark WHERE user_id=$1 AND bookmark_id=$2`, owner, id).Scan(&n.Path, &n.Type, &n.Name, &n.URL, &n.Icon)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &n, err
}

func (s Store) NextSort(ctx context.Context, owner int64, path string) (int64, error) {
	var sort int64
	err := s.db.QueryRow(ctx, `SELECT COALESCE(max(sort),0)+1 FROM bookmark WHERE user_id=$1 AND path=$2`, owner, path).Scan(&sort)
	return sort, err
}

func (s Store) Insert(ctx context.Context, owner int64, n *domain.Node) error {
	return s.db.QueryRow(ctx, `INSERT INTO bookmark(user_id,path,type,name,url,sort,search_key,add_time,create_time,icon)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING bookmark_id`, owner, n.Path, n.Type, n.Name, n.URL, n.Sort, n.SearchKey, n.AddTime, n.CreateTime, n.Icon).Scan(&n.ID)
}

func (s Store) Edit(ctx context.Context, owner int64, n domain.Edit) error {
	_, err := s.db.Exec(ctx, `UPDATE bookmark SET name=$3,url=$4,icon=$5,search_key=$6 WHERE user_id=$1 AND bookmark_id=$2`, owner, n.ID, n.Name, n.URL, n.Icon, n.SearchKey)
	return err
}

func (s Store) MakeGap(ctx context.Context, owner int64, target string, sort int64) error {
	_, err := s.db.Exec(ctx, `UPDATE bookmark SET sort=sort+1 WHERE user_id=$1 AND path=$2 AND sort>=$3`, owner, target, sort)
	return err
}

func (s Store) Repath(ctx context.Context, owner int64, source, destination string) error {
	_, err := s.db.Exec(ctx, `UPDATE bookmark SET path=$3 || substr(path,length($2)+1)
 WHERE user_id=$1 AND (path=$2 OR path LIKE $2 || '.%')`, owner, source, destination)
	return err
}

func (s Store) Position(ctx context.Context, owner, id int64, target string, sort int64) error {
	_, err := s.db.Exec(ctx, `UPDATE bookmark SET path=$3,sort=$4 WHERE user_id=$1 AND bookmark_id=$2`, owner, id, target, sort)
	return err
}

func (s Store) AllLinks(ctx context.Context, owner int64, ids []int64) (bool, error) {
	var valid bool
	err := s.db.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM unnest($2::bigint[]) AS ids(id)
 WHERE NOT EXISTS(SELECT FROM bookmark WHERE user_id=$1 AND bookmark_id=id AND type=0))`, owner, ids).Scan(&valid)
	return valid, err
}

func (s Store) Delete(ctx context.Context, owner int64, ids []int64, paths []string) error {
	prefixes := make([]string, len(paths))
	for i, path := range paths {
		prefixes[i] = path + ".%"
	}
	_, err := s.db.Exec(ctx, `DELETE FROM bookmark WHERE user_id=$1 AND
 (bookmark_id=ANY($2) OR path=ANY($3) OR path LIKE ANY($4))`, owner, ids, paths, prefixes)
	return err
}
