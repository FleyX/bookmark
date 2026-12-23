package repository

import (
	"context"

	"github.com/FleyX/bookmark/internal/accounts/domain"
	"github.com/jackc/pgx/v5"
)

const userColumns = "user_id,username,email,icon,create_time,last_login_time,status,is_admin"

func (r *Accounts) UserPage(ctx context.Context, offset, size int, keyword string) (domain.UserPage, error) {
	const filter = " FROM users WHERE strpos(lower(username),lower($1))>0 OR strpos(lower(email),lower($1))>0"
	var result domain.UserPage
	if err := r.db.QueryRow(ctx, "SELECT count(*)"+filter, keyword).Scan(&result.Total); err != nil {
		return result, err
	}
	rows, err := r.db.Query(ctx, "SELECT "+userColumns+filter+" ORDER BY user_id LIMIT $2 OFFSET $3", keyword, size, offset)
	if err != nil {
		return result, err
	}
	result.List, err = pgx.CollectRows(rows, pgx.RowToStructByPos[domain.ManagedUser])
	return result, err
}

func (r *Accounts) UserDetail(ctx context.Context, id int64) (domain.UserDetail, error) {
	var u domain.UserDetail
	err := r.db.QueryRow(ctx, "SELECT "+userColumns+`,(SELECT count(*) FROM bookmark WHERE user_id=$1 AND type=0)
 FROM users WHERE user_id=$1`, id).Scan(&u.ID, &u.Username, &u.Email, &u.Icon, &u.Created, &u.LastLogin, &u.Status, &u.Admin, &u.Bookmarks)
	return u, err
}

func (r *Accounts) EditUser(ctx context.Context, id int64, name, email string) error {
	return r.db.QueryRow(ctx, "UPDATE users SET username=$2,email=$3 WHERE user_id=$1 RETURNING user_id", id, name, email).Scan(&id)
}

func (r *Accounts) LockContact(ctx context.Context, id int64) (string, string, error) {
	var name, email string
	err := r.db.QueryRow(ctx, "SELECT username,email FROM users WHERE user_id=$1 FOR UPDATE", id).Scan(&name, &email)
	return name, email, err
}

func (r *Accounts) LockAdmin(ctx context.Context, id int64) (bool, error) {
	var enabled bool
	err := r.db.QueryRow(ctx, "SELECT is_admin AND status=1 FROM users WHERE user_id=$1 FOR UPDATE", id).Scan(&enabled)
	return enabled, err
}

func (r *Accounts) OtherAdmin(ctx context.Context, id int64) (bool, error) {
	var other bool
	err := r.db.QueryRow(ctx, "SELECT EXISTS(SELECT FROM users WHERE user_id<>$1 AND status=1 AND is_admin)", id).Scan(&other)
	return other, err
}

func (r *Accounts) SetAdmin(ctx context.Context, id int64, admin bool) error {
	_, err := r.db.Exec(ctx, "UPDATE users SET is_admin=$2 WHERE user_id=$1", id, admin)
	return err
}

func (r *Accounts) SetStatus(ctx context.Context, id int64, status int) error {
	_, err := r.db.Exec(ctx, "UPDATE users SET status=$2 WHERE user_id=$1", id, status)
	return err
}

func (r *Accounts) DeleteUser(ctx context.Context, id int64) error {
	// Only the login counters lack an owner FK. V3–V8 cascade personal
	// records, including sync mappings, and SET NULL on feedback.
	if _, err := r.db.Exec(ctx, `DELETE FROM login_failures f USING users u
 WHERE u.user_id=$1 AND f.identifier IN(lower(u.username),lower(u.email))`, id); err != nil {
		return err
	}
	_, err := r.db.Exec(ctx, `WITH removed AS (DELETE FROM users WHERE user_id=$1 RETURNING user_id)
 INSERT INTO pending_avatar_cleanup SELECT user_id FROM removed`, id)
	return err
}
