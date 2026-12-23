package repository

import (
	"context"

	"github.com/FleyX/bookmark/internal/bookmarks/domain"
	"github.com/jackc/pgx/v5"
)

// Stream keys directly into COPY without retaining another tree of strings.
func (s Store) InsertLinks(ctx context.Context, owner, now int64, count int, link func(int) domain.Node) error {
	columns := []string{"user_id", "path", "name", "url", "icon", "sort", "search_key", "add_time", "create_time", "type"}
	_, err := s.db.CopyFrom(ctx, pgx.Identifier{"bookmark"}, columns, pgx.CopyFromSlice(count, func(index int) ([]any, error) {
		n := link(index)
		return []any{owner, n.Path, n.Name, n.URL, n.Icon, n.Sort, n.SearchKey, n.AddTime, now, 0}, nil
	}))
	return err
}

// WalkImportKeys skips icon payloads and streams existing occurrences in
// sibling order. The importer decides which occurrences match the upload.
func (s Store) WalkImportKeys(ctx context.Context, owner int64, path string, visit func(domain.ImportKey, int64, int64)) error {
	rows, err := s.db.Query(ctx, `SELECT bookmark_id,type,name,url,sort FROM bookmark
 WHERE user_id=$1 AND path=$2 ORDER BY sort,bookmark_id`, owner, path)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, sort int64
		var key domain.ImportKey
		if err := rows.Scan(&id, &key.Kind, &key.Name, &key.URL, &sort); err != nil {
			return err
		}
		visit(key, id, sort)
	}
	return rows.Err()
}
