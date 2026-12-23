package repository

import (
	"context"
	"errors"
	"time"

	"github.com/FleyX/bookmark/internal/accounts/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type database interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type Accounts struct{ db database }

func New(db database) *Accounts { return &Accounts{db} }

var ErrMissing = pgx.ErrNoRows

type Conflict int

const (
	NoConflict Conflict = iota
	DuplicateName
	DuplicateEmail
)

func Duplicate(err error) Conflict {
	var e *pgconn.PgError
	if errors.As(err, &e) && e.Code == "23505" {
		switch e.ConstraintName {
		case "users_name":
			return DuplicateName
		case "users_email":
			return DuplicateEmail
		}
	}
	return NoConflict
}

func (r *Accounts) LockSite(ctx context.Context) (bool, error) {
	var initialized bool
	err := r.db.QueryRow(ctx, "SELECT accounts_initialized FROM site_state WHERE singleton FOR UPDATE").Scan(&initialized)
	return initialized, err
}

func (r *Accounts) Occupied(ctx context.Context) (bool, error) {
	var occupied bool
	err := r.db.QueryRow(ctx, "SELECT EXISTS(SELECT FROM users)").Scan(&occupied)
	return occupied, err
}

func (r *Accounts) MarkInitialized(ctx context.Context) error {
	_, err := r.db.Exec(ctx, "UPDATE site_state SET accounts_initialized=true")
	return err
}

func (r *Accounts) Insert(ctx context.Context, u domain.NewAccount) (int64, error) {
	var id int64
	err := r.db.QueryRow(ctx, `INSERT INTO users(username,email,password,is_admin,github_id,create_time,last_login_time)
 VALUES($1,$2,$3,$4,$5,$6,$6) RETURNING user_id`, u.Name, u.Email, u.Hash, u.Admin, u.GitHubID, time.Now().UnixMilli()).Scan(&id)
	return id, err
}

func (r *Accounts) Profile(ctx context.Context, id int64) (domain.Profile, error) {
	var p domain.Profile
	err := r.db.QueryRow(ctx, `SELECT user_id,github_id,username,email,new_email,icon,password='',create_time,last_login_time,
 version,status,last_active_time,is_admin FROM users WHERE user_id=$1 AND status=1`, id).
		Scan(&p.ID, &p.GitHubID, &p.Username, &p.Email, &p.NewEmail, &p.Icon, &p.NoPassword, &p.Created, &p.LastLogin, &p.Version, &p.Status, &p.Active, &p.Admin)
	return p, err
}

func (r *Accounts) Rename(ctx context.Context, id int64, name string) error {
	return r.db.QueryRow(ctx, "UPDATE users SET username=$2 WHERE user_id=$1 AND status=1 RETURNING user_id", id, name).Scan(&id)
}

func (r *Accounts) UpdateIcon(ctx context.Context, id int64, url string) error {
	return r.db.QueryRow(ctx, "UPDATE users SET icon=$2 WHERE user_id=$1 AND status=1 RETURNING user_id", id, url).Scan(&id)
}

func (r *Accounts) PendingAvatars(ctx context.Context) ([]int64, error) {
	rows, err := r.db.Query(ctx, "SELECT user_id FROM pending_avatar_cleanup")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

func (r *Accounts) AcknowledgeAvatars(ctx context.Context, ids []int64) error {
	_, err := r.db.Exec(ctx, "DELETE FROM pending_avatar_cleanup WHERE user_id=ANY($1)", ids)
	return err
}
