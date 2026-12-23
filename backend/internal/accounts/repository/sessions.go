package repository

import (
	"context"
	"time"

	"github.com/FleyX/bookmark/internal/accounts/domain"
)

func (r *Accounts) Issue(ctx context.Context, token []byte, id int64, expires time.Time) error {
	_, err := r.db.Exec(ctx, "INSERT INTO sessions(token_hash,user_id,expires_at) VALUES($1,$2,$3)", token, id, expires)
	return err
}

func (r *Accounts) Authenticate(ctx context.Context, token []byte) (*domain.User, error) {
	// Only the exact issued token is accepted. Identity, expiry and permissions
	// all come from the database, never from client-provided claims.
	var u domain.User
	err := r.db.QueryRow(ctx, `SELECT user_id,is_admin FROM sessions JOIN users USING(user_id)
 WHERE token_hash=$1 AND expires_at>now() AND status=1`, token).Scan(&u.ID, &u.Admin)
	return &u, err
}

func (r *Accounts) Logout(ctx context.Context, token []byte) error {
	_, err := r.db.Exec(ctx, "DELETE FROM sessions WHERE token_hash=$1", token)
	return err
}

func (r *Accounts) LockSession(ctx context.Context, id int64, parent []byte) (time.Time, error) {
	var expires time.Time
	err := r.db.QueryRow(ctx, `SELECT expires_at FROM sessions
 WHERE user_id=$1 AND token_hash=$2 AND expires_at>clock_timestamp() FOR UPDATE`, id, parent).Scan(&expires)
	return expires, err
}

func (r *Accounts) LockLogin(ctx context.Context, identifier string) (domain.Login, error) {
	var l domain.Login
	err := r.db.QueryRow(ctx, `SELECT user_id,password,status=1 FROM users
 WHERE lower(username)=lower($1) OR lower(email)=lower($1) FOR UPDATE`, identifier).Scan(&l.ID, &l.Hash, &l.Enabled)
	return l, err
}

func (r *Accounts) Attempt(ctx context.Context, identifier string) (int, error) {
	var count int
	err := r.db.QueryRow(ctx, `INSERT INTO login_failures AS f VALUES(lower($1),1,now()+interval '30 minutes')
 ON CONFLICT(identifier) DO UPDATE SET attempts=CASE WHEN f.expires_at<=now() THEN 1 ELSE least(f.attempts+1,6) END,
 expires_at=excluded.expires_at RETURNING attempts`, identifier).Scan(&count)
	return count, err
}

func (r *Accounts) RecordLogin(ctx context.Context, identifier string, id int64) error {
	if _, err := r.db.Exec(ctx, "DELETE FROM login_failures WHERE identifier=lower($1)", identifier); err != nil {
		return err
	}
	if _, err := r.db.Exec(ctx, "UPDATE users SET last_login_time=$1 WHERE user_id=$2", time.Now().UnixMilli(), id); err != nil {
		return err
	}
	return nil
}

func (r *Accounts) Revoke(ctx context.Context, id int64) error {
	_, err := r.db.Exec(ctx, "DELETE FROM sessions WHERE user_id=$1", id)
	return err
}

func (r *Accounts) Cleanup(ctx context.Context) error {
	_, err := r.db.Exec(ctx, `DELETE FROM sessions WHERE expires_at<=now();
 DELETE FROM login_failures WHERE expires_at<=now();
 DELETE FROM password_checks WHERE expires_at<=now();
 DELETE FROM reset_codes WHERE expires_at<=now();
 DELETE FROM email_changes WHERE expires_at<=now()`)
	return err
}
