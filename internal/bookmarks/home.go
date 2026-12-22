package bookmarks

import (
	"context"
	"time"

	"github.com/FleyX/bookmark/internal/siteicons"
	"github.com/jackc/pgx/v5"
)

type Pin struct {
	ID         int64 `json:"id"`
	Owner      int64 `json:"userId"`
	BookmarkID int64 `json:"bookmarkId"`
	Sort       int64 `json:"sort"`
	Created    int64 `json:"createDate,string"`
}

type HomeItem struct {
	ID         *int64 `json:"id"`
	BookmarkID int64  `json:"bookmarkId"`
	Name       string `json:"name"`
	URL        string `json:"url"`
	Icon       string `json:"icon"`
}

func (s Service) Pin(ctx context.Context, owner, id int64) (Pin, error) {
	p := Pin{Owner: owner, BookmarkID: id}
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		// Serialize the limit and sort allocation with other pins and tree mutations.
		var locked int64
		if err := tx.QueryRow(ctx, "SELECT user_id FROM users WHERE user_id=$1 AND status=1 FOR UPDATE", owner).Scan(&locked); err != nil {
			return err
		}
		var valid, duplicate bool
		var count int
		err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM bookmark WHERE user_id=$1 AND bookmark_id=$2 AND type=0),
 count(*), count(*) FILTER(WHERE bookmark_id=$2)>0, COALESCE(max(sort),0)+1 FROM pin_bookmark WHERE user_id=$1`, owner, id).Scan(&valid, &count, &duplicate, &p.Sort)
		switch {
		case err != nil:
			return err
		case !valid:
			return Error("书签不存在或无法固定")
		case duplicate:
			return Error("书签已固定")
		case count >= 20:
			return Error("最多固定20个书签")
		}
		p.Created = time.Now().UnixMilli()
		return tx.QueryRow(ctx, `INSERT INTO pin_bookmark(user_id,bookmark_id,sort,create_date)
 VALUES($1,$2,$3,$4) RETURNING id`, owner, id, p.Sort, p.Created).Scan(&p.ID)
	})
	return p, err
}

func (s Service) Unpin(ctx context.Context, owner, id int64) error {
	_, err := s.DB.Exec(ctx, "DELETE FROM pin_bookmark WHERE user_id=$1 AND id=$2", owner, id)
	return err
}

func (s Service) Visit(ctx context.Context, owner, id int64) error {
	_, err := s.DB.Exec(ctx, "UPDATE bookmark SET visit_num=visit_num+1 WHERE user_id=$1 AND bookmark_id=$2", owner, id)
	return err
}

// Reserve one slot for the add button unless the user has pinned all 20.
func (s Service) Home(ctx context.Context, owner int64) ([]HomeItem, error) {
	rows, err := s.DB.Query(ctx, `WITH pins AS (
 SELECT p.id,b.bookmark_id,b.name,b.url,b.icon,p.sort FROM pin_bookmark p
 JOIN bookmark b USING(user_id,bookmark_id) WHERE p.user_id=$1 AND b.type=0
 ), extra AS (
 SELECT NULL::bigint AS id,bookmark_id,name,url,icon,-visit_num AS sort
 FROM bookmark WHERE user_id=$1 AND type=0 AND bookmark_id NOT IN (SELECT bookmark_id FROM pins)
 ORDER BY visit_num DESC,bookmark_id LIMIT (SELECT greatest(19-count(*),0) FROM pins)
 )
 SELECT id,bookmark_id,name,url,icon FROM (TABLE pins UNION ALL TABLE extra) items
 ORDER BY id IS NULL,sort,id,bookmark_id`, owner)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (HomeItem, error) {
		var item HomeItem
		err := row.Scan(&item.ID, &item.BookmarkID, &item.Name, &item.URL, &item.Icon)
		item.Icon = siteicons.Display(0, item.Icon)
		return item, err
	})
}

// The Java projection only populates four fields. In particular, type, path
// and sort are null and the count is used for ordering only.
type PopularItem struct {
	Node
	Type *int    `json:"type"`
	Path *string `json:"path"`
	Sort *int64  `json:"sort"`
}

func (s Service) Popular(ctx context.Context, owner int64) ([]PopularItem, error) {
	rows, err := s.DB.Query(ctx, `SELECT bookmark_id,name,url,icon FROM bookmark
 WHERE user_id=$1 AND type=0 ORDER BY visit_num DESC,bookmark_id LIMIT 10`, owner)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (PopularItem, error) {
		var n PopularItem
		err := row.Scan(&n.ID, &n.Name, &n.URL, &n.Icon)
		n.Icon = siteicons.Display(0, n.Icon)
		return n, err
	})
}
