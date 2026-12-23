package service

import (
	"context"
	"errors"
	"strings"

	"github.com/FleyX/bookmark/internal/accounts/domain"
	"github.com/FleyX/bookmark/internal/accounts/repository"
	"github.com/FleyX/bookmark/internal/apperr"
)

func (s *Service) OAuth(ctx context.Context, kind, code string, remember bool) (string, error) {
	if kind != "github" {
		return "", apperr.Rule("不支持的登陆方式" + kind)
	}
	if s.config.GitHub == nil {
		return "", apperr.Rule("GitHub 授权请求失败，请稍后重试")
	}
	user, err := s.config.GitHub(ctx, code)
	if err != nil {
		return "", err
	}
	var token string
	err = s.tx.Write(ctx, func(tx Tx) error {
		id, err := s.githubAccount(ctx, tx, user)
		if err != nil {
			return err
		}
		token, err = s.issue(ctx, tx, id, expiry(remember))
		return err
	})
	return token, err
}

func (s *Service) githubAccount(ctx context.Context, tx Tx, user Identity) (int64, error) {
	id, enabled, err := tx.LockGitHub(ctx, user.ID)
	if err == nil {
		if !enabled {
			return 0, domain.Disabled
		}
		return id, nil
	}
	if !errors.Is(err, repository.ErrMissing) {
		return 0, err
	}

	if err := user.ValidateEmail(); err != nil {
		return 0, err
	}
	id, linked, enabled, err := tx.LockBinding(ctx, user.Email)
	if err == nil {
		if err := user.CanLink(linked, enabled); err != nil {
			return 0, err
		}
		return id, tx.LinkGitHub(ctx, id, user.ID)
	}
	if !errors.Is(err, repository.ErrMissing) {
		return 0, err
	}
	taken, err := tx.NameTaken(ctx, user.Login)
	if err != nil {
		return 0, err
	}
	if taken || len(user.Login) > 20 || strings.TrimSpace(user.Login) == "" {
		user.Login = randomID()[:8]
	}

	return tx.create(ctx, domain.NewAccount{Name: user.Login, Email: user.Email, GitHubID: user.ID})
}
