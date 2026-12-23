package service

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/FleyX/bookmark/internal/accounts/domain"
	"github.com/FleyX/bookmark/internal/accounts/repository"
	"github.com/FleyX/bookmark/internal/apperr"
)

func expiry(remember bool) time.Time {
	ttl := 2 * time.Hour
	if remember {
		ttl = 300 * 24 * time.Hour
	}
	return time.Now().Add(ttl).Truncate(time.Second)
}

// Callers lock the owner first so a concurrent password reset cannot leave
// a newly minted session based on old credentials.
func (s *Service) issue(ctx context.Context, tx Tx, id int64, expires time.Time) (string, error) {
	token := s.token(id, time.Now(), expires)

	return token, tx.Issue(ctx, digest(token), id, expires)
}

func (s *Service) Authenticate(ctx context.Context, token string) (*User, error) {
	if !s.signed(token) {
		return nil, nil
	}

	u, err := s.store.Authenticate(ctx, digest(token))
	if errors.Is(err, repository.ErrMissing) {
		return nil, nil
	}
	return u, err
}

func (s *Service) Logout(ctx context.Context, token string) error {
	return s.store.Logout(ctx, digest(token))
}

func (s *Service) PluginSession(ctx context.Context, id int64, parent string) (string, error) {
	var token string
	err := s.tx.Write(ctx, func(tx Tx) error {
		if _, err := tx.lockPassword(ctx, id); err != nil {
			return err
		}

		expires, err := tx.LockSession(ctx, id, digest(parent))
		if err != nil {
			return sessionError(err)
		}
		token, err = s.issue(ctx, tx, id, expires)
		return err
	})
	return token, err
}

func (s *Service) Login(ctx context.Context, identifier, password string, remember bool) (string, error) {
	var token string
	var rejected error
	if len(identifier) > 512 {
		return "", apperr.Invalid("账号密码错误")
	}
	err := s.tx.Write(ctx, func(tx Tx) error {
		login, err := tx.LockLogin(ctx, identifier)
		if err != nil && !errors.Is(err, repository.ErrMissing) {
			return err
		}
		// The upsert locks the counter even for unknown names. Commit failures,
		// including the sliding lockout window, before reporting a form error.
		count, err := tx.Attempt(ctx, identifier)
		if err != nil {
			return err
		}
		if err = login.Check(password, count); err != nil {
			if errors.Is(err, domain.Disabled) {
				return err
			}
			rejected = err
			return nil
		}
		if err = tx.RecordLogin(ctx, identifier, login.ID); err != nil {
			return err
		}
		token, err = s.issue(ctx, tx, login.ID, expiry(remember))
		return err
	})
	if err != nil {
		return "", err
	}
	return token, rejected
}

// Expiration checks are synchronous. Retry pending avatar removals even
// when the previous process stopped before its first cleanup tick.
func (s *Service) Cleanup(ctx context.Context, files *os.Root) {
	s.CleanupAvatars(ctx, files)
	ticker := time.NewTicker(15 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.CleanupAvatars(ctx, files)
			_ = s.store.Cleanup(ctx)
		}
	}
}
