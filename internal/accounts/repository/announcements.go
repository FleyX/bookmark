package repository

import (
	"context"

	"github.com/FleyX/bookmark/internal/accounts/domain"
	"github.com/jackc/pgx/v5"
)

func (r *Accounts) LockAnnouncementDate(ctx context.Context, id int64) (int64, error) {
	var since int64
	err := r.db.QueryRow(ctx, "SELECT last_sync_announce_date FROM users WHERE user_id=$1 FOR UPDATE", id).Scan(&since)
	return since, err
}

func (r *Accounts) SyncAnnouncements(ctx context.Context, id, since, now int64) error {
	if _, err := r.db.Exec(ctx, `INSERT INTO user_notify_announce(user_id,notify_announce_id)
 SELECT $1,notify_announce_id FROM notify_announce WHERE created_date>$2 ON CONFLICT DO NOTHING`, id, since); err != nil {
		return err
	}
	if _, err := r.db.Exec(ctx, "UPDATE users SET last_sync_announce_date=$2 WHERE user_id=$1", id, now); err != nil {
		return err
	}
	return nil
}

func (r *Accounts) Announcements(ctx context.Context, id int64, status int32, now int64) ([]domain.Announcement, error) {
	rows, err := r.db.Query(ctx, `SELECT notify_announce_id,title,content,coalesce(read_date,0)
 FROM user_notify_announce JOIN notify_announce USING(notify_announce_id)
 WHERE user_id=$1 AND status=$2::integer AND ($2<>0 OR (start_date<$3 AND end_date>$3))
 ORDER BY notify_announce_id`, id, status, now)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[domain.Announcement])
}

func (r *Accounts) ReadAnnouncement(ctx context.Context, id, announcement, now int64) error {
	_, err := r.db.Exec(ctx, "UPDATE user_notify_announce SET status=1,read_date=$3 WHERE user_id=$1 AND notify_announce_id=$2", id, announcement, now)
	return err
}
