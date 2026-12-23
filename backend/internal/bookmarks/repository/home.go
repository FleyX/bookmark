package repository

import (
	"context"

	"github.com/FleyX/bookmark/internal/bookmarks/domain"
	"github.com/jackc/pgx/v5"
)

func (s Store) PinState(ctx context.Context, owner, id int64) (domain.PinState, error) {
	var p domain.PinState
	err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT FROM bookmark WHERE user_id=$1 AND bookmark_id=$2 AND type=0),
 count(*), count(*) FILTER(WHERE bookmark_id=$2)>0, COALESCE(max(sort),0)+1 FROM pin_bookmark WHERE user_id=$1`, owner, id).Scan(&p.Valid, &p.Count, &p.Duplicate, &p.NextSort)

	return p, err
}

func (s Store) InsertPin(ctx context.Context, p *domain.Pin) error {
	return s.db.QueryRow(ctx, `INSERT INTO pin_bookmark(user_id,bookmark_id,sort,create_date)
 VALUES($1,$2,$3,$4) RETURNING id`, p.Owner, p.BookmarkID, p.Sort, p.Created).Scan(&p.ID)
}

func (s Store) Unpin(ctx context.Context, owner, id int64) error {
	_, err := s.db.Exec(ctx, "DELETE FROM pin_bookmark WHERE user_id=$1 AND id=$2", owner, id)
	return err
}

func (s Store) Visit(ctx context.Context, owner, id int64) error {
	_, err := s.db.Exec(ctx, "UPDATE bookmark SET visit_num=visit_num+1 WHERE user_id=$1 AND bookmark_id=$2", owner, id)
	return err
}

// Reserve one slot for the add button unless the user has pinned all 20.
func (s Store) Home(ctx context.Context, owner int64) ([]domain.HomeItem, error) {
	rows, err := s.db.Query(ctx, `WITH pins AS (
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
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.HomeItem, error) {
		var item domain.HomeItem
		err := row.Scan(&item.ID, &item.BookmarkID, &item.Name, &item.URL, &item.Icon)
		return item, err
	})
}

func (s Store) Popular(ctx context.Context, owner int64) ([]domain.Node, error) {
	rows, err := s.db.Query(ctx, `SELECT bookmark_id,name,url,icon FROM bookmark
 WHERE user_id=$1 AND type=0 ORDER BY visit_num DESC,bookmark_id LIMIT 10`, owner)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Node, error) {
		var n domain.Node
		err := row.Scan(&n.ID, &n.Name, &n.URL, &n.Icon)
		return n, err
	})
}

// RefreshIcons requeues only missing icons. A pending request stays coalesced.
func (s Store) RefreshIcons(ctx context.Context, owner int64, all bool) error {
	_, err := s.db.Exec(ctx, `UPDATE bookmark SET icon_pending=true WHERE ($1 OR user_id=$2)
 AND type=0 AND icon='' AND NOT icon_pending AND url ~* '^https?://'`, all, owner)
	return err
}
