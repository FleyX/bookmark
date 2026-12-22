package bookmarks

import "time"

type matchKey struct {
	folder     bool
	title, url string
}

func key(title string, url *string, overwrite bool) matchKey {
	if url == nil {
		return matchKey{folder: true, title: title}
	}
	value := *url
	if overwrite {
		value = canonicalURL(value)
	}
	return matchKey{title: title, url: value}
}

func (s *syncSession) merge() (any, error) {
	copies := map[string]int64{}
	seen := map[int64]bool{}
	for _, c := range s.in.CopyAssociations {
		if c == nil {
			return nil, Error("复制条目对应关系不完整")
		}
		id := *c.AppBookmarkID
		if seen[id] || copies[c.ChromeID] != 0 {
			return nil, Error("复制条目对应关系存在重复项")
		}
		if s.current[id] == nil {
			return nil, Error("复制条目不在当前应用同步目录内")
		}
		if s.parents[c.ChromeID] != c.ChromeParentID {
			return nil, Error("复制条目不在当前 Chrome 同步目录位置")
		}
		seen[id] = true
		copies[c.ChromeID] = id
	}
	if err := s.register(); err != nil {
		return nil, err
	}
	if err := s.mergeChildren(s.rootPath, &s.tree, s.in.ChromeTree, copies); err != nil {
		return nil, err
	}
	if err := s.saveMappings(s.tree); err != nil {
		return nil, err
	}
	return map[string]any{"pairId": s.in.PairID, "tree": s.tree}, nil
}

// Match independently in each sibling list. A moved folder loses all old
// descendant bindings even if their immediate Chrome parents still match.
func (s *syncSession) mergeChildren(path string, app *[]*SyncNode, chrome []*ChromeNode, copies map[string]int64) error {
	byID := map[int64]*SyncNode{}
	byChrome := map[string]*ChromeNode{}
	for _, c := range chrome {
		byChrome[c.ID] = c
	}
	var sort int64
	for _, n := range *app {
		id := *n.AppID
		sort = max(sort, s.sorts[id])
		byID[id] = n
		if n.ChromeID != nil {
			c := byChrome[*n.ChromeID]
			if c == nil || (c.URL == nil) != (n.URL == nil) {
				clearBinding(n)
			}
		}
	}
	used := map[string]bool{}
	for _, n := range *app {
		if n.ChromeID != nil {
			used[*n.ChromeID] = true
		}
	}
	for _, c := range chrome {
		n := byID[copies[c.ID]]
		if !used[c.ID] && n != nil && n.ChromeID == nil && (n.URL == nil) == (c.URL == nil) {
			n.ChromeID = &c.ID
			used[c.ID] = true
		}
	}
	available := map[matchKey][]*SyncNode{}
	for _, n := range *app {
		if n.ChromeID == nil {
			k := key(n.Title, n.URL, false)
			available[k] = append(available[k], n)
		}
	}
	for _, c := range chrome {
		if used[c.ID] {
			continue
		}
		k := key(*c.Title, c.URL, false)
		if matches := available[k]; len(matches) > 0 {
			matches[0].ChromeID = &c.ID
			available[k] = matches[1:]
			continue
		}
		n := &SyncNode{ChromeID: &c.ID, Title: *c.Title, URL: c.URL}
		if c.URL == nil {
			n.Children = []*SyncNode{}
		}
		sort++
		if err := s.insertNode(n, path, sort); err != nil {
			return err
		}
		*app = append(*app, n)
	}
	for _, n := range *app {
		if n.URL == nil && n.ChromeID != nil {
			c := byChrome[*n.ChromeID]
			if err := s.mergeChildren(childPath(path, *n.AppID), &n.Children, c.Children, copies); err != nil {
				return err
			}
		}
	}
	return nil
}

func clearBinding(n *SyncNode) {
	n.ChromeID = nil
	for _, child := range n.Children {
		clearBinding(child)
	}
}

func (s *syncSession) insertNode(n *SyncNode, path string, sort int64) error {
	if len(path) > 500 {
		return Error("Chrome 目录路径超过数据库长度限制：" + n.Title)
	}
	kind, url := 1, ""
	if n.URL != nil {
		kind, url = 0, *n.URL
	}
	search := SearchKey(n.Title, url)
	if len(search) > 65535 {
		return Error("Chrome 节点搜索索引超过数据库长度限制：" + n.Title)
	}
	s.changed = true
	return s.tx.QueryRow(s.ctx, `INSERT INTO bookmark(user_id,path,type,name,url,sort,search_key,add_time,create_time)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$8) RETURNING bookmark_id`, s.owner, path, kind, n.Title, url, sort, search, time.Now().UnixMilli()).Scan(&n.AppID)
}

// The owner lock covers loading the original bindings and writing the
// replacement. Cascaded deletes of obsolete rows are safe to repeat.
func (s *syncSession) saveMappings(tree []*SyncNode) error {
	// Keep creation times and remove stale bindings before inserting
	// replacements so swaps cannot violate either one-to-one key.
	remove, ids, chrome := mappingChanges(s.mappings, tree)
	if len(remove) > 0 {
		_, err := s.tx.Exec(s.ctx, `DELETE FROM bookmark_sync_item
 WHERE user_id=$1 AND pair_id=$2 AND app_bookmark_id=ANY($3)`, s.owner, s.in.PairID, remove)
		if err != nil {
			return err
		}
	}
	if len(ids) == 0 {
		return nil
	}
	_, err := s.tx.Exec(s.ctx, `INSERT INTO bookmark_sync_item(user_id,pair_id,app_bookmark_id,chrome_id,create_time)
 SELECT $1,$2,id,cid,$5 FROM unnest($3::bigint[],$4::text[]) AS m(id,cid)`, s.owner, s.in.PairID, ids, chrome, time.Now().UnixMilli())
	return err
}

// Consume matching entries in a single walk. Only stale or replaced IDs remain.
func mappingChanges(existing map[int64]string, tree []*SyncNode) (remove, ids []int64, chrome []string) {
	var visit func([]*SyncNode)
	visit = func(nodes []*SyncNode) {
		for _, n := range nodes {
			if n.ChromeID != nil {
				id := *n.AppID
				if old, ok := existing[id]; ok && old == *n.ChromeID {
					delete(existing, id)
				} else {
					ids = append(ids, id)
					chrome = append(chrome, *n.ChromeID)
				}
			}
			visit(n.Children)
		}
	}
	visit(tree)
	for id := range existing {
		remove = append(remove, id)
	}
	return
}
