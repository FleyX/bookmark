package bookmarks

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type importKey struct {
	kind      int
	name, url string
}

type entry struct {
	importKey
	added    int64
	icon     string
	children []*entry
}

func (s Service) Import(ctx context.Context, owner int64, path, filename string, data []byte) error {
	if len(data) == 0 {
		return Error("书签文件为空")
	}
	oneEnv := strings.HasSuffix(strings.ToLower(filename), ".db3")
	var nodes []*entry
	var err error
	if oneEnv {
		nodes, err = readOneEnv(ctx, data)
	} else {
		nodes, err = readHTML(data)
	}
	if err != nil {
		return err
	}
	return s.Mutate(ctx, owner, func(tx pgx.Tx) error {
		if path != "" {
			if _, err := requireFolder(ctx, tx, owner, &path); err != nil {
				return err
			}
		}
		imp := importer{tx: tx, owner: owner, oneEnv: oneEnv, now: time.Now().UnixMilli()}
		if err := imp.list(ctx, path, nodes, true); err != nil {
			return err
		}
		if len(imp.links) == 0 {
			return nil
		}
		// Stream search keys into COPY instead of keeping a second tree of strings.
		columns := []string{"user_id", "path", "name", "url", "icon", "sort", "search_key", "add_time", "create_time", "type"}
		_, err := tx.CopyFrom(ctx, pgx.Identifier{"bookmark"}, columns, pgx.CopyFromSlice(len(imp.links), func(index int) ([]any, error) {
			n := imp.links[index]
			return []any{owner, n.path, n.name, n.url, n.icon, n.sort, SearchKey(n.name, n.url), n.added, imp.now, 0}, nil
		}))
		return err
	})
}

type importedLink struct {
	*entry
	path string
	sort int64
}

type importer struct {
	tx         pgx.Tx
	owner, now int64
	oneEnv     bool
	links      []importedLink
}

func (i *importer) list(ctx context.Context, path string, nodes []*entry, existing bool) error {
	if len(path) > 500 {
		return Error("书签目录层级过深")
	}
	if len(nodes) == 0 {
		return nil
	}
	matches := make(map[importKey][]int64)
	var sort int64
	if existing {
		rows, err := i.tx.Query(ctx, `SELECT bookmark_id,type,name,url,sort FROM bookmark
 WHERE user_id=$1 AND path=$2 ORDER BY sort,bookmark_id`, i.owner, path)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var key importKey
			if err = rows.Scan(&id, &key.kind, &key.name, &key.url, &sort); err != nil {
				return err
			}
			if i.oneEnv {
				key.url = ""
			}
			matches[key] = append(matches[key], id)
		}
		if err = rows.Err(); err != nil {
			return err
		}
	}
	// HTML consumes each pre-existing occurrence once. OneEnv matches by name
	// and starts numbering the children of a new category at zero.
	if i.oneEnv && !existing {
		sort = -1
	}
	for _, n := range nodes {
		key := n.importKey
		if i.oneEnv {
			key.url = ""
		}
		ids := matches[key]
		var id int64
		if len(ids) > 0 {
			id = ids[0]
			if !i.oneEnv {
				matches[key] = ids[1:]
			}
		} else {
			if !fitsBookmark(n.name, n.url) {
				return invalidRequest
			}
			sort++
			if n.kind == 0 {
				i.links = append(i.links, importedLink{n, path, sort})
			} else {
				search := ""
				if !i.oneEnv {
					search = SearchKey(n.name, n.url)
				}
				err := i.tx.QueryRow(ctx, `INSERT INTO bookmark(user_id,path,type,name,url,sort,search_key,add_time,create_time)
 VALUES($1,$2,1,$3,'',$4,$5,$6,$7) RETURNING bookmark_id`, i.owner, path, n.name, sort, search, n.added, i.now).Scan(&id)
				if err != nil {
					return err
				}
			}
			if i.oneEnv {
				matches[key] = []int64{id}
			}
		}
		if n.kind == 1 {
			if err := i.list(ctx, path+"."+strconv.FormatInt(id, 10), n.children, len(ids) > 0); err != nil {
				return err
			}
		}
	}
	return nil
}
