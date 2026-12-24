package service

import (
	"context"

	"github.com/FleyX/bookmark/internal/feedback/domain"
)

type Store interface {
	Insert(context.Context, domain.Feedback) error
}

type Service struct{ store Store }

func New(store Store) *Service { return &Service{store} }

func (s *Service) Submit(ctx context.Context, id int64, kind, content string) error {
	entry, err := domain.New(id, kind, content)
	if err != nil {
		return err
	}
	return s.store.Insert(ctx, entry)
}
