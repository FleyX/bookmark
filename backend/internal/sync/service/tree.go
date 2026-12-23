package service

import (
	"github.com/FleyX/bookmark/internal/apperr"
	bookmarks "github.com/FleyX/bookmark/internal/bookmarks/service"
	"github.com/FleyX/bookmark/internal/sync/domain"
)

func (s *session) merge() (any, error) {
	if err := s.Merge(); err != nil {
		return nil, err
	}
	if err := s.register(); err != nil {
		return nil, err
	}
	if err := s.insertMerged(s.Tree, s.RootPath); err != nil {
		return nil, err
	}
	if err := s.saveMappings(s.Tree); err != nil {
		return nil, err
	}
	return MergeResult{s.In.PairID, s.Tree}, nil
}

// Merge appends new siblings without reordering existing items. Allocate
// their IDs before descending, preserving the original insertion order.
func (s *session) insertMerged(nodes []*domain.SyncNode, path string) error {
	var sort int64
	for _, n := range nodes {
		if n.AppID != nil {
			sort = max(sort, s.sorts[*n.AppID])
			continue
		}
		sort++
		if err := s.insertNode(n, path, sort); err != nil {
			return err
		}
	}
	for _, n := range nodes {
		if n.URL == nil && n.ChromeID != nil {
			if err := s.insertMerged(n.Children, childPath(path, *n.AppID)); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *session) insertNode(n *domain.SyncNode, path string, sort int64) error {
	if len(path) > 500 {
		return apperr.Rule("Chrome 目录路径超过数据库长度限制：" + n.Title)
	}
	row := bookmarks.Node{Type: 1, Path: path, Sort: sort, Name: n.Title}
	if n.URL != nil {
		row.Type, row.URL = 0, *n.URL
	}
	if err := s.writer.SaveNode(s.ctx, &row); err != nil {
		return err
	}
	n.AppID = &row.ID
	return nil
}

// The owner lock covers loading the original bindings and writing the
// replacement. Cascaded deletes of obsolete rows are safe to repeat.
func (s *session) saveMappings(tree []*domain.SyncNode) error {
	// Keep creation times and remove stale bindings before inserting
	// replacements so swaps cannot violate either one-to-one key.
	remove, ids, chrome := domain.MappingChanges(s.Mappings, tree)

	return s.store.SaveMappings(s.ctx, s.Owner, s.In.PairID, remove, ids, chrome)
}

// Only IDs found under the locked root can be removed. Other profiles' pairs
// and mappings follow retained IDs or cascade with removed records.
func (s *session) replaceTree(tree []*domain.SyncNode) error {
	retained := map[int64]bool{}
	if err := s.writeChildren(tree, s.RootPath, retained); err != nil {
		return err
	}
	// An outer profile may move whole branches across an inner pair's
	// boundary. Prune only after all descendants have their final paths.
	if s.moved {
		if err := s.store.PruneMovedMappings(s.ctx, s.Owner, *s.In.AppRootBookmarkID, s.RootPath); err != nil {
			return err
		}
	}
	var obsolete []int64
	for id := range s.Current {
		if !retained[id] {
			obsolete = append(obsolete, id)
		}
	}
	return s.writer.DeleteNodes(s.ctx, obsolete)
}

func (s *session) writeChildren(nodes []*domain.SyncNode, path string, retained map[int64]bool) error {
	for i, n := range nodes {
		sort := int64(i + 1)
		if n.AppID == nil {
			if err := s.insertNode(n, path, sort); err != nil {
				return err
			}
		} else {
			id := *n.AppID
			if s.Current[id] == nil || retained[id] {
				return bookmarks.StaleNode
			}
			retained[id] = true
			if err := s.updateNode(n, path, sort); err != nil {
				return err
			}
		}
		if err := s.writeChildren(n.Children, childPath(path, *n.AppID), retained); err != nil {
			return err
		}
	}
	return nil
}

func (s *session) updateNode(n *domain.SyncNode, path string, sort int64) error {
	if len(path) > 500 {
		return apperr.Rule("Chrome 目录路径超过数据库长度限制：" + n.Title)
	}
	id := *n.AppID
	old := s.Current[id]
	sameURL := old.URL == nil && n.URL == nil || old.URL != nil && n.URL != nil && *old.URL == *n.URL
	if s.paths[id] == path && s.sorts[id] == sort && old.Title == n.Title && sameURL {
		return nil
	}
	value := ""
	if n.URL != nil {
		value = *n.URL
	}
	if s.paths[id] != path {
		s.moved = true
	}
	return s.writer.SaveNode(s.ctx, &bookmarks.Node{ID: id, Path: path, Sort: sort, Name: n.Title, URL: value})
}
