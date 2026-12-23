package service

import (
	"context"
	"errors"
	"strings"

	"github.com/FleyX/bookmark/internal/accounts/domain"
	"github.com/FleyX/bookmark/internal/accounts/repository"
	"github.com/FleyX/bookmark/internal/apperr"
)

func (s *Service) UserPage(ctx context.Context, page, size int, keyword string) (UserPage, error) {
	var result UserPage
	size = min(max(size, 1), 100)
	err := s.tx.ReadSnapshot(ctx, func(tx Tx) error {
		var err error
		result, err = tx.UserPage(ctx, (max(page, 1)-1)*size, size, strings.TrimSpace(keyword))
		return err
	})
	return result, err
}

func (s *Service) UserDetail(ctx context.Context, id int64) (domain.UserDetail, error) {
	u, err := s.store.UserDetail(ctx, id)
	return u, manageError(err)
}

func manageError(err error) error {
	if errors.Is(err, repository.ErrMissing) {
		return apperr.Invalid("用户不存在")
	}
	switch repository.Duplicate(err) {
	case repository.DuplicateName:
		return apperr.Invalid("用户名已存在")
	case repository.DuplicateEmail:
		return apperr.Invalid("邮箱已存在")
	}
	return err
}

func (s *Service) CreateUser(ctx context.Context, name, email, password string) error {
	if err := domain.ValidateNewUser(name, email, password); err != nil {
		return err
	}
	return s.tx.Write(ctx, func(tx Tx) error {
		_, err := tx.create(ctx, domain.NewAccount{Name: name, Email: email, Hash: passwordHash(password), GitHubID: -1})
		return manageError(err)
	})
}

func (s *Service) EditUser(ctx context.Context, id int64, name, email string) error {
	if err := domain.ValidateProfile(name, email); err != nil {
		return err
	}
	return manageError(s.store.EditUser(ctx, id, name, email))
}

func (s *Service) ResetUserPassword(ctx context.Context, id int64, password string) error {
	if strings.TrimSpace(password) == "" {
		return apperr.Invalid("密码不能为空")
	}
	if err := domain.ValidateReset(password); err != nil {
		return err
	}
	return s.tx.Write(ctx, func(tx Tx) error {
		name, email, err := tx.LockContact(ctx, id)
		if err != nil {
			return manageError(err)
		}
		return tx.resetCredentials(ctx, id, name, email, password)
	})
}

// Serialize changes to the set of enabled administrators. Read the current
// membership after obtaining the lock, in a new READ COMMITTED snapshot.
func (s *Service) changeAccess(ctx context.Context, id int64, removing bool, change func(Tx) error) error {
	return s.tx.ReadCommitted(ctx, func(tx Tx) error {
		if _, err := tx.LockSite(ctx); err != nil {
			return err
		}
		enabled, err := tx.LockAdmin(ctx, id)
		if err != nil {
			return manageError(err)
		}
		if removing {
			var other bool
			if enabled {
				other, err = tx.OtherAdmin(ctx, id)
				if err != nil {
					return err
				}
			}
			if err := domain.CheckRemoval(enabled, other); err != nil {
				return err
			}
		}
		return change(tx)
	})
}

func (s *Service) SetAdmin(ctx context.Context, id int64, admin bool) error {
	return s.changeAccess(ctx, id, !admin, func(tx Tx) error { return tx.SetAdmin(ctx, id, admin) })
}

func (s *Service) SetStatus(ctx context.Context, id int64, status int) error {
	if err := domain.ValidateStatus(status); err != nil {
		return err
	}
	return s.changeAccess(ctx, id, status == 0, func(tx Tx) error {
		if err := tx.SetStatus(ctx, id, status); err != nil {
			return err
		}
		if status == 0 {
			return tx.Revoke(ctx, id)
		}
		return nil
	})
}

func (s *Service) DeleteUser(ctx context.Context, id int64) error {
	return s.changeAccess(ctx, id, true, func(tx Tx) error { return tx.DeleteUser(ctx, id) })
}
