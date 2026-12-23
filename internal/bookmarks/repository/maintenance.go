package repository

import (
	"context"

	"github.com/FleyX/bookmark/internal/bookmarks/domain"
	"github.com/jackc/pgx/v5"
)

// Lock in stable order. Subsequent queries use these IDs to exclude
// accounts created mid-run.
func (s Store) MaintenanceOwners(ctx context.Context, owner *int64) ([]int64, error) {
	rows, err := s.db.Query(ctx, `SELECT user_id FROM users WHERE $1::bigint IS NULL OR user_id=$1 ORDER BY user_id FOR UPDATE`, owner)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

func (s Store) WalkPaths(ctx context.Context, ids []int64, visit func(int64, domain.Node)) error {
	rows, err := s.db.Query(ctx, `SELECT user_id,path,bookmark_id,type FROM bookmark
 WHERE $1::bigint[] IS NULL OR user_id=ANY($1) ORDER BY user_id,path`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var owner int64
		var n domain.Node
		if err := rows.Scan(&owner, &n.Path, &n.ID, &n.Type); err != nil {
			return err
		}
		visit(owner, n)
	}
	return rows.Err()
}

func (s Store) DeletePaths(ctx context.Context, owner int64, paths []string) error {
	_, err := s.db.Exec(ctx, "DELETE FROM bookmark WHERE user_id=$1 AND path=ANY($2::varchar[])", owner, paths)
	return err
}

func (s Store) SearchBatch(ctx context.Context, last int64, owners []int64) ([]domain.Node, error) {
	rows, err := s.db.Query(ctx, `SELECT bookmark_id,name,url FROM bookmark
 WHERE bookmark_id>$1 AND user_id=ANY($2) ORDER BY bookmark_id LIMIT 1000`, last, owners)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Node, error) {
		var n domain.Node
		err := row.Scan(&n.ID, &n.Name, &n.URL)
		return n, err
	})
}

func (s Store) SaveKeys(ctx context.Context, ids []int64, keys []string) error {
	_, err := s.db.Exec(ctx, `UPDATE bookmark b SET search_key=k.key
 FROM unnest($1::bigint[],$2::text[]) k(id,key) WHERE b.bookmark_id=k.id AND b.search_key<>k.key`, ids, keys)
	return err
}

func (s Store) BumpVersions(ctx context.Context, owners []int64) error {
	_, err := s.db.Exec(ctx, "UPDATE users SET version=version+1 WHERE user_id=ANY($1)", owners)
	return err
}
