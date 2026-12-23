package service

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"github.com/FleyX/bookmark/internal/accounts/domain"
	"github.com/FleyX/bookmark/internal/accounts/repository"
	"github.com/FleyX/bookmark/internal/apperr"
)

func (s *Service) send(ctx context.Context, email, subject, body string) error {
	if s.config.Mail == nil || s.config.Mail(ctx, email, subject, body) != nil {
		return apperr.Rule("发送邮件失败")
	}
	return nil
}

func (s *Service) UpdateEmail(ctx context.Context, id int64, old *string, email string) error {
	if err := domain.ValidateEmailChange(old, email); err != nil {
		return err
	}
	return s.tx.Write(ctx, func(tx Tx) error {
		hash, err := tx.lockPassword(ctx, id)
		if err != nil {
			return err
		}
		if !domain.Matches(hash, *old) {
			return apperr.Rule("密码校验失败，无法更新email")
		}

		exists, err := tx.EmailExists(ctx, email)
		if err != nil {
			return err
		}
		if exists {
			return apperr.Rule("邮箱已经被注册")
		}
		host, err := url.Parse(s.config.Host)
		if err != nil || host.Host == "" || (host.Scheme != "https" && host.Scheme != "http") {
			return apperr.Rule("发送邮件失败")
		}
		secret := randomID()
		link := strings.TrimRight(s.config.Host, "/") + "/public/verifyEmail?key=" + secret
		if err = s.send(ctx, email, "验证邮箱", "请在24小时内访问以下链接验证邮箱：\r\n"+link); err != nil {
			return err
		}

		return tx.SaveEmailChange(ctx, id, digest(secret), email)
	})
}

func (s *Service) VerifyEmail(ctx context.Context, secret string) error {
	return s.tx.Write(ctx, func(tx Tx) error {
		key := digest(secret)
		err := tx.LockEmailChange(ctx, key)
		var id int64
		if err == nil {
			id, err = tx.ApplyEmailChange(ctx, key)
		}
		if errors.Is(err, repository.ErrMissing) {
			return apperr.Rule("验证链接已失效，请重新申请")
		}
		if repository.Duplicate(err) == repository.DuplicateEmail {
			return apperr.Rule("邮箱已经被注册")
		}
		if err != nil {
			return err
		}

		return tx.RemoveEmailChange(ctx, id)
	})
}
