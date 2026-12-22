package accounts

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// The 1.6.0 profile form is stricter than registration.
var renamePattern = regexp.MustCompile("^[a-zA-Z0-9]{1,10}$")

func (s *Service) Rename(ctx context.Context, id int64, name string) error {
	if strings.TrimSpace(name) == "" {
		return form("不能为空")
	}
	if !renamePattern.MatchString(name) {
		return form("用户名为1-10位的数字或字母组合")
	}
	tag, err := s.DB.Exec(ctx, "UPDATE users SET username=$2 WHERE user_id=$1 AND status=1", id, name)
	if duplicate(err) == "users_name" {
		return failure("用户名已经被注册")
	}
	if err == nil && tag.RowsAffected() == 0 {
		return ErrSession
	}
	return err
}

func (s *Service) Feedback(ctx context.Context, id int64, kind, content string) error {
	if content == "" {
		return form("内容不能为空")
	}
	_, err := s.DB.Exec(ctx, "INSERT INTO feedback(user_id,type,content) VALUES($1,$2,$3)", id, strings.ToLower(kind), content)
	return err
}

type Announcement struct {
	ID      int64   `json:"notifyAnnounceId"`
	Title   string  `json:"title"`
	Content *string `json:"content"`
	Read    int64   `json:"readDate,string"`
}

func (s *Service) Announcements(ctx context.Context, id int64, status int32) ([]Announcement, error) {
	var list []Announcement
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var since int64
		if err := tx.QueryRow(ctx, "SELECT last_sync_announce_date FROM users WHERE user_id=$1 FOR UPDATE", id).Scan(&since); err != nil {
			return err
		}
		now := time.Now().UnixMilli()
		if _, err := tx.Exec(ctx, `INSERT INTO user_notify_announce(user_id,notify_announce_id)
 SELECT $1,notify_announce_id FROM notify_announce WHERE created_date>$2 ON CONFLICT DO NOTHING`, id, since); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE users SET last_sync_announce_date=$2 WHERE user_id=$1", id, now); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT notify_announce_id,title,content,coalesce(read_date,0)
 FROM user_notify_announce JOIN notify_announce USING(notify_announce_id)
 WHERE user_id=$1 AND status=$2::integer AND ($2<>0 OR (start_date<$3 AND end_date>$3))
 ORDER BY notify_announce_id`, id, status, now)
		if err != nil {
			return err
		}
		list, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Announcement])
		return err
	})
	return list, err
}

func (s *Service) ReadAnnouncement(ctx context.Context, id, announcement int64) error {
	_, err := s.DB.Exec(ctx, "UPDATE user_notify_announce SET status=1,read_date=$3 WHERE user_id=$1 AND notify_announce_id=$2", id, announcement, time.Now().UnixMilli())
	return err
}
