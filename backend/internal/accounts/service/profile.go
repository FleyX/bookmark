package service

import (
	"context"
	"time"

	"github.com/FleyX/bookmark/internal/accounts/domain"
	"github.com/FleyX/bookmark/internal/accounts/repository"
	"github.com/FleyX/bookmark/internal/apperr"
)

func (s *Service) Rename(ctx context.Context, id int64, name string) error {
	if err := domain.ValidateRename(name); err != nil {
		return err
	}
	err := s.store.Rename(ctx, id, name)
	if repository.Duplicate(err) == repository.DuplicateName {
		return apperr.Rule("用户名已经被注册")
	}
	return sessionError(err)
}

func (s *Service) Announcements(ctx context.Context, id int64, status int32) ([]Announcement, error) {
	var list []Announcement
	err := s.tx.Write(ctx, func(tx Tx) error {
		since, err := tx.LockAnnouncementDate(ctx, id)
		if err != nil {
			return err
		}
		now := time.Now().UnixMilli()
		if err := tx.SyncAnnouncements(ctx, id, since, now); err != nil {
			return err
		}
		list, err = tx.Announcements(ctx, id, status, now)
		return err
	})
	return list, err
}

func (s *Service) ReadAnnouncement(ctx context.Context, id, announcement int64) error {
	return s.store.ReadAnnouncement(ctx, id, announcement, time.Now().UnixMilli())
}
