package bookmarks

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

func readOneEnv(ctx context.Context, data []byte) ([]*entry, error) {
	dir, err := os.MkdirTemp("", "bookmark-oneenv-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	file, err := filepath.Abs(filepath.Join(dir, "backup.db3"))
	if err != nil {
		return nil, err
	}
	if err = os.WriteFile(file, data, 0600); err != nil {
		return nil, err
	}
	uri := url.URL{Scheme: "file", Path: file, RawQuery: "mode=ro&immutable=1&_pragma=trusted_schema(0)&_pragma=query_only(1)&_pragma=temp_store(memory)"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	c, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	if _, err = sqlite.Limit(c, sqlite3.SQLITE_LIMIT_LENGTH, 10<<20); err != nil {
		return nil, err
	}
	// Treat uploads as data only. Reject views, virtual tables and generated columns.
	var tables int
	if err = c.QueryRowContext(ctx, `SELECT count(*) FROM pragma_table_list
 WHERE schema='main' AND type='table' AND name IN ('on_categorys','on_links')
 AND NOT EXISTS(SELECT 1 FROM pragma_table_xinfo(pragma_table_list.name) WHERE hidden<>0)`).Scan(&tables); err != nil || tables != 2 {
		return nil, invalidRequest
	}
	var folders []*entry
	byID := make(map[int64]*entry)
	byName := make(map[string]*entry)
	// Bound decoded data as well as the file size (a malformed DB can share pages).
	budget := 20 << 20
	for i, query := range []string{
		"SELECT id, name, '', add_time FROM on_categorys",
		"SELECT fid, title, url, add_time FROM on_links",
	} {
		rows, err := c.QueryContext(ctx, query)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		folder := i == 0
		for rows.Next() {
			var id, seconds sql.NullInt64
			var name, link sql.NullString
			if err = rows.Scan(&id, &name, &link, &seconds); err != nil {
				return nil, err
			}
			budget -= len(name.String) + len(link.String) + 128
			if budget < 0 {
				return nil, invalidRequest
			}
			n := &entry{added: importTime(seconds.Int64)}
			n.name, n.url = name.String, link.String
			if seconds.Int64 == 0 {
				n.added = time.Now().UnixMilli()
			}
			if folder {
				if byID[id.Int64] != nil {
					return nil, invalidRequest
				}
				// OneEnv can use multiple IDs for a single named category.
				if existing := byName[n.name]; existing != nil {
					byID[id.Int64] = existing
					continue
				}
				byName[n.name] = n
				n.kind = 1
				byID[id.Int64] = n
				folders = append(folders, n)
			} else {
				parent := byID[id.Int64]
				if parent == nil {
					return nil, invalidRequest
				}
				parent.children = append(parent.children, n)
			}
		}
		if err = rows.Err(); err != nil {
			return nil, err
		}
	}
	return folders, nil
}
