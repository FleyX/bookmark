package repository

import (
	"context"

	"github.com/FleyX/bookmark/internal/bookmarks/domain"
	"github.com/jackc/pgx/v5"
)

func (s Store) Version(ctx context.Context, owner int64) (int, error) {
	var v int
	err := s.db.QueryRow(ctx, "SELECT version FROM users WHERE user_id=$1", owner).Scan(&v)
	return v, err
}

func (s Store) Tree(ctx context.Context, owner int64) (map[string][]domain.Node, error) {
	rows, err := s.db.Query(ctx, `SELECT bookmark_id,path,type,name,url,icon,sort,search_key FROM bookmark
  WHERE user_id=$1 ORDER BY path,sort,bookmark_id`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	t := make(map[string][]domain.Node)
	for rows.Next() {
		var n domain.Node
		if err := rows.Scan(&n.ID, &n.Path, &n.Type, &n.Name, &n.URL, &n.Icon, &n.Sort, &n.SearchKey); err != nil {
			return nil, err
		}
		t[n.Path] = append(t[n.Path], n)
	}
	return t, rows.Err()
}

func (s Store) List(ctx context.Context, owner int64, path *string) ([]domain.Node, error) {
	rows, err := s.db.Query(ctx, `SELECT bookmark_id,path,type,name,url,icon,sort FROM bookmark
 WHERE user_id=$1 AND path=$2 ORDER BY sort,bookmark_id`, owner, path)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Node, error) {
		var n domain.Node
		err := row.Scan(&n.ID, &n.Path, &n.Type, &n.Name, &n.URL, &n.Icon, &n.Sort)
		return n, err
	})
}
