package service

import (
	"context"

	"github.com/FleyX/bookmark/internal/apperr"
	"github.com/FleyX/bookmark/internal/preferences/domain"
)

type Engine = domain.Engine

type Store interface {
	List(context.Context, int64) ([]Engine, error)
	Insert(context.Context, int64, Engine) error
	Update(context.Context, int64, Engine) (bool, error)
}

type Selection interface {
	LockOwner(context.Context, int64) error
	FindForUpdate(context.Context, int64, int64, string) (Engine, bool, error)
	Delete(context.Context, int64, int64) error
	SetDefault(context.Context, int64, int64) error
}

type Service struct {
	store       Store
	transaction func(context.Context, func(Selection) error) error
}

func New(store Store, transaction func(context.Context, func(Selection) error) error) *Service {
	return &Service{store, transaction}
}

// Initialize runs inside the transaction that creates the account.
func Initialize(ctx context.Context, store Store, id int64) error {
	for _, e := range domain.Defaults() {
		if err := store.Insert(ctx, id, e); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) List(ctx context.Context, id int64) ([]Engine, error) { return s.store.List(ctx, id) }

func (s *Service) Save(ctx context.Context, id int64, e Engine, insert bool) error {
	if err := e.Validate(); err != nil {
		return err
	}
	if insert {
		e.Checked = 0
		return s.store.Insert(ctx, id, e)
	}
	changed, err := s.store.Update(ctx, id, e)
	if err == nil && !changed {
		return domain.MissingEngine
	}
	return err
}

// Serialize default changes and deletion for this owner. Legacy clients
// identify the desired default by its icon instead of its numeric ID.
func (s *Service) SelectEngine(ctx context.Context, id, engineID int64, icon string, remove bool) error {
	return s.transaction(ctx, func(tx Selection) error {
		if err := tx.LockOwner(ctx, id); err != nil {
			return err
		}
		e, found, err := tx.FindForUpdate(ctx, id, engineID, icon)
		if err != nil {
			return err
		}
		if !found {
			if icon != "" {
				return apperr.Rule("搜索引擎不存在")
			}
			return domain.MissingEngine
		}
		if remove {
			if err := e.CanDelete(); err != nil {
				return err
			}
			return tx.Delete(ctx, id, e.ID)
		}
		return tx.SetDefault(ctx, id, e.ID)
	})
}
