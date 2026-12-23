package repository

import (
	"context"
	"errors"

	"github.com/FleyX/bookmark/internal/preferences/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type database interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type Engines struct{ db database }

func New(db database) *Engines { return &Engines{db} }

func (r *Engines) List(ctx context.Context, id int64) ([]domain.Engine, error) {
	rows, err := r.db.Query(ctx, "SELECT id,user_id,checked::int,name,url,icon FROM search_engine WHERE user_id=$1 ORDER BY id", id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[domain.Engine])
}

func (r *Engines) Insert(ctx context.Context, id int64, e domain.Engine) error {
	_, err := r.db.Exec(ctx, "INSERT INTO search_engine(user_id,name,url,icon,checked) VALUES($1,$2,$3,$4,$5)", id, e.Name, e.URL, e.Icon, e.Checked == 1)
	return err
}

func (r *Engines) Update(ctx context.Context, id int64, e domain.Engine) (bool, error) {
	tag, err := r.db.Exec(ctx, "UPDATE search_engine SET name=$3,url=$4,icon=$5 WHERE user_id=$1 AND id=$2", id, e.ID, e.Name, e.URL, e.Icon)
	return tag.RowsAffected() != 0, err
}

func (r *Engines) LockOwner(ctx context.Context, id int64) error {
	_, err := r.db.Exec(ctx, "SELECT user_id FROM users WHERE user_id=$1 FOR UPDATE", id)
	return err
}

func (r *Engines) FindForUpdate(ctx context.Context, id, engineID int64, icon string) (domain.Engine, bool, error) {
	var e domain.Engine
	err := r.db.QueryRow(ctx, `SELECT id,checked::int FROM search_engine WHERE user_id=$1 AND
 (($3='' AND id=$2) OR ($3<>'' AND icon=$3)) ORDER BY id LIMIT 1 FOR UPDATE`, id, engineID, icon).Scan(&e.ID, &e.Checked)
	if errors.Is(err, pgx.ErrNoRows) {
		return e, false, nil
	}
	return e, err == nil, err
}

func (r *Engines) Delete(ctx context.Context, id, engineID int64) error {
	_, err := r.db.Exec(ctx, "DELETE FROM search_engine WHERE user_id=$1 AND id=$2", id, engineID)
	return err
}

func (r *Engines) SetDefault(ctx context.Context, id, engineID int64) error {
	_, err := r.db.Exec(ctx, "UPDATE search_engine SET checked=(id=$2) WHERE user_id=$1 AND (checked OR id=$2)", id, engineID)
	return err
}
