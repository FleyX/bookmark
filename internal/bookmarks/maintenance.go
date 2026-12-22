package bookmarks

import (
	"context"
	"strconv"

	"github.com/jackc/pgx/v5"
)

// Take the same owner locks as tree and sync writers, in stable order. Scope
// subsequent queries to these IDs so accounts created mid-run are excluded.
func maintenanceOwners(ctx context.Context, tx pgx.Tx, owner *int64) ([]int64, error) {
	rows, err := tx.Query(ctx, `SELECT user_id FROM users WHERE $1::bigint IS NULL OR user_id=$1 ORDER BY user_id FOR UPDATE`, owner)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// ProblemPaths returns distinct invalid paths per affected account, including
// disabled accounts for site-wide operations. A personal request always passes
// a non-nil owner taken from the authenticated session.
func (s Service) ProblemPaths(ctx context.Context, owner *int64, remove bool) (map[int64][]string, error) {
	result := make(map[int64][]string)
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var ids []int64
		if remove {
			var err error
			ids, err = maintenanceOwners(ctx, tx, owner)
			if err != nil || len(ids) == 0 {
				return err
			}
		} else if owner != nil {
			ids = []int64{*owner}
		}
		// C collation puts a path before every descendant. Only register a
		// folder when its entire parent chain has already been validated.
		rows, err := tx.Query(ctx, `SELECT user_id,path,bookmark_id,type FROM bookmark
 WHERE $1::bigint[] IS NULL OR user_id=ANY($1) ORDER BY user_id,path`, ids)
		if err != nil {
			return err
		}
		defer rows.Close()
		var current int64
		var folders map[string]bool
		for rows.Next() {
			var user, id int64
			var path string
			var kind int
			if err := rows.Scan(&user, &path, &id, &kind); err != nil {
				return err
			}
			if folders == nil || current != user {
				current = user
				folders = map[string]bool{"": true}
			}
			if !folders[path] {
				paths := result[user]
				if len(paths) == 0 || paths[len(paths)-1] != path {
					result[user] = append(paths, path)
				}
			} else if kind == 1 {
				folders[path+"."+strconv.FormatInt(id, 10)] = true
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if remove {
			for _, user := range ids {
				if paths := result[user]; len(paths) > 0 {
					// Every record at this exact path is invalid for this owner.
					// Bookmark FKs remove dependent Pins, pairs and mappings.
					if _, err := tx.Exec(ctx, "DELETE FROM bookmark WHERE user_id=$1 AND path=ANY($2::varchar[])", user, paths); err != nil {
						return err
					}
					if err := bumpVersion(ctx, tx, user); err != nil {
						return err
					}
				}
			}
		}
		return nil
	})
	return result, err
}

func (s Service) RebuildSearch(ctx context.Context) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		owners, err := maintenanceOwners(ctx, tx, nil)
		if err != nil {
			return err
		}
		var last int64
		for {
			rows, err := tx.Query(ctx, `SELECT bookmark_id,name,url FROM bookmark
 WHERE bookmark_id>$1 AND user_id=ANY($2) ORDER BY bookmark_id LIMIT 1000`, last, owners)
			if err != nil {
				return err
			}
			var ids []int64
			var keys []string
			for rows.Next() {
				var name, url string
				if err := rows.Scan(&last, &name, &url); err != nil {
					rows.Close()
					return err
				}
				ids = append(ids, last)
				keys = append(keys, SearchKey(name, url))
			}
			if err := rows.Err(); err != nil {
				return err
			}
			if len(ids) == 0 {
				break
			}
			if _, err := tx.Exec(ctx, `UPDATE bookmark b SET search_key=k.key
 FROM unnest($1::bigint[],$2::text[]) k(id,key) WHERE b.bookmark_id=k.id AND b.search_key<>k.key`, ids, keys); err != nil {
				return err
			}
		}
		// Java invalidates even an empty or unchanged tree on a full rebuild.
		_, err = tx.Exec(ctx, "UPDATE users SET version=version+1 WHERE user_id=ANY($1)", owners)
		return err
	})
}
