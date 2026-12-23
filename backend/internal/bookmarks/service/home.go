package service

import (
	"context"
	"time"

	"github.com/FleyX/bookmark/internal/bookmarks/domain"
)

type HomeItem = domain.HomeItem
type Pin = domain.Pin

func (s Service) Pin(ctx context.Context, owner, id int64) (Pin, error) {
	p := Pin{Owner: owner, BookmarkID: id}
	err := s.within(ctx, func(tx Transaction) error {
		return tx.WithOwner(ctx, owner, func(*Writer) error {
			state, err := tx.store.PinState(ctx, owner, id)
			if err != nil {
				return err
			}
			if err = state.Check(); err != nil {
				return err
			}
			p.Sort = state.NextSort
			p.Created = time.Now().UnixMilli()
			return tx.store.InsertPin(ctx, &p)
		})
	})
	return p, err
}

func (s Service) Unpin(ctx context.Context, owner, id int64) error {
	return s.store.Unpin(ctx, owner, id)
}

func (s Service) Visit(ctx context.Context, owner, id int64) error {
	return s.store.Visit(ctx, owner, id)
}

func (s Service) Home(ctx context.Context, owner int64) ([]HomeItem, error) {
	items, err := s.store.Home(ctx, owner)
	for i, item := range items {
		items[i].Icon = s.icons.Display(0, item.Icon)
	}
	return items, err
}

func (s Service) Popular(ctx context.Context, owner int64) ([]Node, error) {
	nodes, err := s.store.Popular(ctx, owner)
	s.display(nodes)
	return nodes, err
}

func (s Service) RefreshIcons(ctx context.Context, owner int64, all bool) error {
	return s.store.RefreshIcons(ctx, owner, all)
}
