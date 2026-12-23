package repository

import (
	"context"

	"github.com/FleyX/bookmark/internal/siteicons/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Queue struct{ Pool *pgxpool.Pool }

func (q Queue) Pending(ctx context.Context) ([]domain.Task, error) {
	rows, err := q.Pool.Query(ctx, `SELECT bookmark_id,user_id,url FROM bookmark WHERE icon_pending
 ORDER BY bookmark_id LIMIT 64`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Task, error) {
		var t domain.Task
		err := row.Scan(&t.ID, &t.Owner, &t.Target)
		return t, err
	})
}

type Writer struct{ Tx pgx.Tx }

func (w Writer) LockOwner(ctx context.Context, owner int64) (bool, error) {
	tag, err := w.Tx.Exec(ctx, "SELECT FROM users WHERE user_id=$1 FOR UPDATE", owner)
	return tag.RowsAffected() > 0, err
}

func (w Writer) Complete(ctx context.Context, owner int64, items []domain.Task, icon string) (bool, error) {
	ids := make([]int64, len(items))
	urls := make([]string, len(items))
	for i, t := range items {
		ids[i], urls[i] = t.ID, t.Target
	}
	tag, err := w.Tx.Exec(ctx, `UPDATE bookmark b SET icon=$4,icon_pending=false
 FROM unnest($2::bigint[],$3::text[]) AS expected(id,target)
 WHERE b.user_id=$1 AND b.bookmark_id=expected.id AND b.url=expected.target
 AND b.type=0 AND b.icon='' AND b.icon_pending`, owner, ids, urls, icon)
	return tag.RowsAffected() > 0, err
}

func (w Writer) BumpVersion(ctx context.Context, owner int64) error {
	_, err := w.Tx.Exec(ctx, "UPDATE users SET version=version+1 WHERE user_id=$1", owner)
	return err
}
