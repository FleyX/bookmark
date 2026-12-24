package service

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/FleyX/bookmark/internal/bookmarks/domain"
	"github.com/FleyX/bookmark/internal/bookmarks/repository"
)

type entry struct {
	domain.ImportKey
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
		nodes, err = readHTML(data, s.icons.Inline)
	}
	if err != nil {
		return err
	}
	return s.mutate(ctx, owner, func(tx Transaction) error {
		store := tx.store
		if path != "" {
			if _, err := requireFolder(ctx, store, owner, &path); err != nil {
				return err
			}
		}
		imp := importer{store: store, owner: owner, oneEnv: oneEnv, now: time.Now().UnixMilli()}
		if err := imp.list(ctx, path, nodes, true); err != nil {
			return err
		}
		if len(imp.links) == 0 {
			return nil
		}
		return store.InsertLinks(ctx, owner, imp.now, len(imp.links), func(index int) Node {
			n := imp.links[index]
			return Node{Path: n.path, Name: n.Name, URL: n.URL, Icon: n.icon, Sort: n.sort, SearchKey: SearchKey(n.Name, n.URL), AddTime: &n.added}
		})
	})
}

type importedLink struct {
	*entry
	path string
	sort int64
}

type importer struct {
	store      repository.Store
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
	matches := domain.NewMatches(i.oneEnv)
	var sort int64
	if existing {
		err := i.store.WalkImportKeys(ctx, i.owner, path, func(key domain.ImportKey, id, position int64) {
			sort = position
			matches.Remember(key, id)
		})
		if err != nil {
			return err
		}
	} else if i.oneEnv {
		// Children of a new OneEnv category start at zero.
		sort = -1
	}
	for _, n := range nodes {
		id, found := matches.Take(n.ImportKey)
		if !found {
			if !domain.FitsBookmark(n.Name, n.URL) {
				return invalidRequest
			}
			sort++
			if n.Kind == 0 {
				i.links = append(i.links, importedLink{n, path, sort})
			} else {
				search := ""
				if !i.oneEnv {
					search = SearchKey(n.Name, n.URL)
				}
				folder := Node{Type: 1, Path: path, Name: n.Name, Sort: sort, SearchKey: search, AddTime: &n.added, CreateTime: &i.now}
				if err := i.store.Insert(ctx, i.owner, &folder); err != nil {
					return err
				}
				id = folder.ID
			}
			if i.oneEnv {
				matches.Remember(n.ImportKey, id)
			}
		}
		if n.Kind == 1 {
			if err := i.list(ctx, path+"."+strconv.FormatInt(id, 10), n.children, found); err != nil {
				return err
			}
		}
	}
	return nil
}
