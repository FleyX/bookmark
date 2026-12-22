package accounts

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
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
func (s *Service) issue(ctx context.Context, tx pgx.Tx, id int64, expires time.Time) (string, error) {
	token := s.token(id, time.Now(), expires)
	_, err := tx.Exec(ctx, "INSERT INTO sessions(token_hash,user_id,expires_at) VALUES($1,$2,$3)", digest(token), id, expires)
	return token, err
}

func (s *Service) Authenticate(ctx context.Context, token string) (*User, error) {
	if !s.signed(token) {
		return nil, nil
	}
	// Only the exact issued token is accepted. Identity, expiry and permissions
	// all come from the database, never from client-provided claims.
	var u User
	err := s.DB.QueryRow(ctx, `SELECT user_id,is_admin FROM sessions JOIN users USING(user_id)
 WHERE token_hash=$1 AND expires_at>now() AND status=1`, digest(token)).Scan(&u.ID, &u.Admin)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &u, err
}

func (s *Service) Logout(ctx context.Context, token string) error {
	_, err := s.DB.Exec(ctx, "DELETE FROM sessions WHERE token_hash=$1", digest(token))
	return err
}

func (s *Service) PluginSession(ctx context.Context, id int64, parent string) (string, error) {
	var token string
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := lockPassword(ctx, tx, id); err != nil {
			return err
		}
		var expires time.Time
		err := tx.QueryRow(ctx, `SELECT expires_at FROM sessions
 WHERE user_id=$1 AND token_hash=$2 AND expires_at>clock_timestamp() FOR UPDATE`, id, digest(parent)).Scan(&expires)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrSession
		}
		if err != nil {
			return err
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
		return "", form("账号密码错误")
	}
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var id int64
		var hash string
		var enabled bool
		err := tx.QueryRow(ctx, `SELECT user_id,password,status=1 FROM users
 WHERE lower(username)=lower($1) OR lower(email)=lower($1) FOR UPDATE`, identifier).Scan(&id, &hash, &enabled)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		// The upsert locks the counter even for unknown names. Commit failures,
		// including the sliding lockout window, before reporting a form error.
		var count int
		err = tx.QueryRow(ctx, `INSERT INTO login_failures AS f VALUES(lower($1),1,now()+interval '30 minutes')
 ON CONFLICT(identifier) DO UPDATE SET attempts=CASE WHEN f.expires_at<=now() THEN 1 ELSE least(f.attempts+1,6) END,
 expires_at=excluded.expires_at RETURNING attempts`, identifier).Scan(&count)
		if err != nil {
			return err
		}
		if count > 5 {
			rejected = form("您已连续输错密码5次，请30分钟后再试，或联系管理员处理")
			return nil
		}
		if !matches(hash, password) {
			rejected = form("账号密码错误")
			return nil
		}
		if !enabled {
			return disabled
		}
		if _, err = tx.Exec(ctx, "DELETE FROM login_failures WHERE identifier=lower($1)", identifier); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE users SET last_login_time=$1 WHERE user_id=$2", time.Now().UnixMilli(), id); err != nil {
			return err
		}
		token, err = s.issue(ctx, tx, id, expiry(remember))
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
			_, _ = s.DB.Exec(ctx, `DELETE FROM sessions WHERE expires_at<=now();
 DELETE FROM login_failures WHERE expires_at<=now();
 DELETE FROM password_checks WHERE expires_at<=now();
 DELETE FROM reset_codes WHERE expires_at<=now();
 DELETE FROM email_changes WHERE expires_at<=now()`)
		}
	}
}
