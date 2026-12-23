package repository

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

type OneEnvRow struct {
	Folder      bool
	ID, Seconds int64
	Name, URL   string
}

var ErrInvalidBackup = errors.New("invalid OneEnv backup")

func ReadOneEnv(ctx context.Context, data []byte, visit func(OneEnvRow) error) error {
	dir, err := os.MkdirTemp("", "bookmark-oneenv-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	file, err := filepath.Abs(filepath.Join(dir, "backup.db3"))
	if err != nil {
		return err
	}
	if err = os.WriteFile(file, data, 0600); err != nil {
		return err
	}
	uri := url.URL{Scheme: "file", Path: file, RawQuery: "mode=ro&immutable=1&_pragma=trusted_schema(0)&_pragma=query_only(1)&_pragma=temp_store(memory)"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	c, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	if _, err = sqlite.Limit(c, sqlite3.SQLITE_LIMIT_LENGTH, 10<<20); err != nil {
		return err
	}
	// Treat uploads as data only. Reject views, virtual tables and generated columns.
	var tables int
	if err = c.QueryRowContext(ctx, `SELECT count(*) FROM pragma_table_list
 WHERE schema='main' AND type='table' AND name IN ('on_categorys','on_links')
 AND NOT EXISTS(SELECT 1 FROM pragma_table_xinfo(pragma_table_list.name) WHERE hidden<>0)`).Scan(&tables); err != nil {
		return err
	}
	if tables != 2 {
		return ErrInvalidBackup
	}
	// Bound decoded data as well as the file size (a malformed DB can share pages).
	budget := 20 << 20
	for i, query := range []string{
		"SELECT id, name, '', add_time FROM on_categorys",
		"SELECT fid, title, url, add_time FROM on_links",
	} {
		rows, err := c.QueryContext(ctx, query)
		if err != nil {
			return err
		}
		defer rows.Close()
		folder := i == 0
		for rows.Next() {
			var id, seconds sql.NullInt64
			var name, link sql.NullString
			if err = rows.Scan(&id, &name, &link, &seconds); err != nil {
				return err
			}
			budget -= len(name.String) + len(link.String) + 128
			if budget < 0 {
				return ErrInvalidBackup
			}

			if err = visit(OneEnvRow{folder, id.Int64, seconds.Int64, name.String, link.String}); err != nil {
				return err
			}
		}
		if err = rows.Err(); err != nil {
			return err
		}
	}
	return nil
}
