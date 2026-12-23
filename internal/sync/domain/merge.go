package domain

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

func (s *Plan) Merge() error {
	copies := map[string]int64{}
	seen := map[int64]bool{}
	for _, c := range s.In.CopyAssociations {
		if c == nil {
			return Error("复制条目对应关系不完整")
		}
		id := *c.AppBookmarkID
		if seen[id] || copies[c.ChromeID] != 0 {
			return Error("复制条目对应关系存在重复项")
		}
		if s.Current[id] == nil {
			return Error("复制条目不在当前应用同步目录内")
		}
		if s.Parents[c.ChromeID] != c.ChromeParentID {
			return Error("复制条目不在当前 Chrome 同步目录位置")
		}
		seen[id] = true
		copies[c.ChromeID] = id
	}

	s.mergeChildren(&s.Tree, s.In.ChromeTree, copies)
	return nil
}

// Match independently in each sibling list. A moved folder loses all old
// descendant bindings even if their immediate Chrome parents still match.
func (s *Plan) mergeChildren(app *[]*SyncNode, chrome []*ChromeNode, copies map[string]int64) {
	byID := map[int64]*SyncNode{}
	byChrome := map[string]*ChromeNode{}
	for _, c := range chrome {
		byChrome[c.ID] = c
	}

	for _, n := range *app {
		byID[*n.AppID] = n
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
		*app = append(*app, n)
	}
	for _, n := range *app {
		if n.URL == nil && n.ChromeID != nil {
			c := byChrome[*n.ChromeID]
			s.mergeChildren(&n.Children, c.Children, copies)
		}
	}
}

func clearBinding(n *SyncNode) {
	n.ChromeID = nil
	for _, child := range n.Children {
		clearBinding(child)
	}
}

// Consume matching entries in a single walk. Only stale or replaced IDs remain.
func MappingChanges(existing map[int64]string, tree []*SyncNode) (remove, ids []int64, chrome []string) {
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
