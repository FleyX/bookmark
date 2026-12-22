package accounts

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
)

func lockPassword(ctx context.Context, tx pgx.Tx, id int64) (string, error) {
	var hash string
	err := tx.QueryRow(ctx, "SELECT password FROM users WHERE user_id=$1 AND status=1 FOR UPDATE", id).Scan(&hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrSession
	}
	return hash, err
}

func (s *Service) CheckPassword(ctx context.Context, id int64, password string) (string, error) {
	action := randomID()
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		hash, err := lockPassword(ctx, tx, id)
		if err != nil {
			return err
		}
		if !matches(hash, password) {
			return form("密码错误,请重试")
		}
		_, err = tx.Exec(ctx, "INSERT INTO password_checks VALUES($1,$2,now()+interval '5 minutes')", digest(action), id)
		return err
	})
	return action, err
}

var (
	alphanumeric = regexp.MustCompile(`^[a-zA-Z0-9]{6,20}$`)
	digit        = regexp.MustCompile(`[0-9]`)
	letter       = regexp.MustCompile(`[a-zA-Z]`)
)

func (s *Service) ChangePassword(ctx context.Context, id int64, old, password string) error {
	if strings.TrimSpace(password) == "" {
		return form("不能为空")
	}
	if !alphanumeric.MatchString(password) || !digit.MatchString(password) || !letter.MatchString(password) {
		return form("密码为6-20位数字和字母组合")
	}
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		hash, err := lockPassword(ctx, tx, id)
		if err != nil {
			return err
		}
		if hash != "" && !matches(hash, old) {
			return failure("旧密码错误")
		}
		return setPassword(ctx, tx, id, password)
	})
}

func setPassword(ctx context.Context, tx pgx.Tx, id int64, password string) error {
	if _, err := tx.Exec(ctx, "UPDATE users SET password=$1 WHERE user_id=$2", passwordKey(password, randomID()), id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM password_checks WHERE user_id=$1", id); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "DELETE FROM reset_codes WHERE user_id=$1", id)
	return err
}

func (s *Service) SendCode(ctx context.Context, email string) error {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return err
	}
	code := fmt.Sprintf("%06d", n.Int64())
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var id int64
		var address string
		err := tx.QueryRow(ctx, "SELECT user_id,email FROM users WHERE lower(email)=lower($1) FOR UPDATE", email).Scan(&id, &address)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err = s.send(ctx, address, "签签世界重置密码验证码", code+" 是您的验证码，注意验证码有效期为15分钟哦！"); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO reset_codes VALUES($1,$2,$3,clock_timestamp()+interval '15 minutes')
 ON CONFLICT(user_id) DO UPDATE SET email=excluded.email,code_hash=excluded.code_hash,expires_at=excluded.expires_at`, id, address, s.mac(code))
		return err
	})
}

func (s *Service) ResetPassword(ctx context.Context, email, password, code string) error {
	if !passwordPattern.MatchString(password) {
		return form("密码为6-18位数字、字母或下划线")
	}
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var id int64
		var name, address string
		err := tx.QueryRow(ctx, "SELECT user_id,username,email FROM users WHERE lower(email)=lower($1) FOR UPDATE", email).Scan(&id, &name, &address)
		if errors.Is(err, pgx.ErrNoRows) {
			return form("用户不存在")
		}
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM reset_codes WHERE user_id=$1 AND email=$2 AND code_hash=$3 AND expires_at>clock_timestamp()`, id, address, s.mac(code))
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return form("验证码错误")
		}
		return resetCredentials(ctx, tx, id, name, address, password)
	})
}

func resetCredentials(ctx context.Context, tx pgx.Tx, id int64, name, address, password string) error {
	if err := setPassword(ctx, tx, id, password); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM sessions WHERE user_id=$1", id); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "DELETE FROM login_failures WHERE identifier IN(lower($1),lower($2))", name, address)
	return err
}
