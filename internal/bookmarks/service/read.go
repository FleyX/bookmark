package service

import (
	"context"

	"github.com/FleyX/bookmark/internal/bookmarks/repository"
)

type Tree map[string][]Node
type Snapshot struct {
	UserID  int64
	Version int
	Tree    Tree
}

func (s Service) Version(ctx context.Context, owner int64) (int, error) {
	return s.store.Version(ctx, owner)
}

func (s Service) display(nodes []Node) {
	for i, n := range nodes {
		nodes[i].Icon = s.icons.Display(n.Type, n.Icon)
	}
}

func (s Service) tree(ctx context.Context, store repository.Store, owner int64) (Tree, error) {
	tree, err := store.Tree(ctx, owner)
	for _, nodes := range tree {
		s.display(nodes)
	}
	return tree, err
}

func (s Service) Tree(ctx context.Context, owner int64) (Tree, error) {
	return s.tree(ctx, s.store, owner)
}

func (s Service) Snapshot(ctx context.Context, owner int64) (Snapshot, error) {
	snap := Snapshot{UserID: owner}
	err := s.snapshot(ctx, func(store repository.Store) error {
		var err error
		if snap.Version, err = store.Version(ctx, owner); err != nil {
			return err
		}
		snap.Tree, err = s.tree(ctx, store, owner)
		return err
	})
	return snap, err
}

func (s Service) List(ctx context.Context, owner int64, path *string) ([]Node, error) {
	nodes, err := s.store.List(ctx, owner, path)
	s.display(nodes)
	return nodes, err
}
