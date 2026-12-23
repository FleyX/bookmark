package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"

	"github.com/FleyX/bookmark/internal/accounts/domain"
	"github.com/FleyX/bookmark/internal/accounts/repository"
	"github.com/FleyX/bookmark/internal/apperr"
)

func (tx Tx) lockPassword(ctx context.Context, id int64) (string, error) {
	hash, err := tx.LockPassword(ctx, id)
	return hash, sessionError(err)
}

func (s *Service) CheckPassword(ctx context.Context, id int64, password string) (string, error) {
	action := randomID()
	err := s.tx.Write(ctx, func(tx Tx) error {
		hash, err := tx.lockPassword(ctx, id)
		if err != nil {
			return err
		}
		if !domain.Matches(hash, password) {
			return apperr.Invalid("密码错误,请重试")
		}
		return tx.SaveCheck(ctx, id, digest(action))
	})
	return action, err
}

func (s *Service) ChangePassword(ctx context.Context, id int64, old, password string) error {
	if err := domain.ValidateChange(password); err != nil {
		return err
	}
	return s.tx.Write(ctx, func(tx Tx) error {
		hash, err := tx.lockPassword(ctx, id)
		if err != nil {
			return err
		}
		if hash != "" && !domain.Matches(hash, old) {
			return apperr.Rule("旧密码错误")
		}
		return tx.SetPassword(ctx, id, passwordHash(password))
	})
}

func (s *Service) SendCode(ctx context.Context, email string) error {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return err
	}
	code := fmt.Sprintf("%06d", n.Int64())
	return s.tx.Write(ctx, func(tx Tx) error {
		id, _, address, err := tx.LockByEmail(ctx, email)
		if errors.Is(err, repository.ErrMissing) {
			return nil
		}
		if err != nil {
			return err
		}
		if err = s.send(ctx, address, "签签世界重置密码验证码", code+" 是您的验证码，注意验证码有效期为15分钟哦！"); err != nil {
			return err
		}

		return tx.SaveCode(ctx, id, address, s.mac(code))
	})
}

func (s *Service) ResetPassword(ctx context.Context, email, password, code string) error {
	if err := domain.ValidateReset(password); err != nil {
		return err
	}
	return s.tx.Write(ctx, func(tx Tx) error {
		id, name, address, err := tx.LockByEmail(ctx, email)
		if errors.Is(err, repository.ErrMissing) {
			return apperr.Invalid("用户不存在")
		}
		if err != nil {
			return err
		}
		used, err := tx.ConsumeCode(ctx, id, address, s.mac(code))
		if err != nil {
			return err
		}
		if !used {
			return apperr.Invalid("验证码错误")
		}
		return tx.resetCredentials(ctx, id, name, address, password)
	})
}

func (tx Tx) resetCredentials(ctx context.Context, id int64, name, address, password string) error {
	if err := tx.SetPassword(ctx, id, passwordHash(password)); err != nil {
		return err
	}
	if err := tx.Revoke(ctx, id); err != nil {
		return err
	}
	return tx.ClearFailures(ctx, name, address)
}
