package service

import (
	"context"
	"errors"
	"testing"

	"github.com/FleyX/bookmark/internal/bookmarks/domain"
)

type memoryPositions struct {
	node Node
	err  error
}

func (p *memoryPositions) Find(_ context.Context, owner, id int64) (*Node, error) {
	if owner == 1 && id == p.node.ID {
		return &p.node, nil
	}
	return nil, p.err
}
func (p *memoryPositions) NextSort(context.Context, int64, string) (int64, error) { return 8, nil }
func (p *memoryPositions) MakeGap(context.Context, int64, string, int64) error    { return p.err }
func (p *memoryPositions) Repath(context.Context, int64, string, string) error    { return p.err }
func (p *memoryPositions) Position(_ context.Context, owner, id int64, path string, sort int64) error {
	p.node.Path, p.node.Sort = path, sort
	return nil
}

func TestMoveFailures(t *testing.T) {
	ctx := t.Context()
	source, root := ".1", ""
	m := Move{BookmarkID: 2, SourcePath: &source, TargetPath: &root, Sort: -1}
	store := &memoryPositions{node: Node{ID: 2, Type: 1, Path: source}}
	sentinel := errors.New("mapping failure")
	prune := func(_ context.Context, owner, id int64, path string) error {
		if owner != 1 || id != 2 || path != ".2" || store.node.Path != "" || store.node.Sort != 8 {
			t.Fatal("wrong destination", store.node, path)
		}
		return sentinel
	}
	if err := moveNode(ctx, store, prune, 1, m); err != sentinel {
		t.Fatal(err)
	}
	if err := moveNode(ctx, store, prune, 1, m); err != domain.StaleNode {
		t.Fatal(err)
	}
	m.SourcePath, m.TargetPath = &root, &source
	if err := moveNode(ctx, store, prune, 1, m); err != domain.StaleFolder {
		t.Fatal(err)
	}
	store.err = errors.New("folder lookup failure")
	if err := moveNode(ctx, store, prune, 1, m); err != store.err {
		t.Fatal(err)
	}
}
