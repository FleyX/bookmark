// Package repository stores sync pairs, item associations and V33 receipts
// using the transaction supplied by the application.
package repository

import (
	"context"
	"errors"
	"time"

	"github.com/FleyX/bookmark/internal/sync/domain"
	"github.com/jackc/pgx/v5"
)

type Store struct{ Tx pgx.Tx }

// State polling normally needs no receipt. Never fetch a large result for
// another owner or an unrelated operation.
func (s Store) Pair(ctx context.Context, owner int64, id, operation string, overwrite bool) (*domain.Pair, error) {
	var p domain.Pair
	p.PairID = id
	err := s.Tx.QueryRow(ctx, `SELECT user_id,profile_uuid,chrome_root_id,app_root_bookmark_id,
 COALESCE(last_operation_id,''),CASE WHEN user_id=$2 AND ($3 OR last_operation_id=$4) THEN last_operation_result END
 FROM bookmark_sync_pair WHERE pair_id=$1`, id, owner, overwrite, operation).Scan(&p.Owner, &p.ProfileUUID, &p.ChromeRoot, &p.Root, &p.LastID, &p.Receipt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &p, err
}

func (s Store) Peers(ctx context.Context, owner int64, id string) ([]domain.Pair, error) {
	rows, err := s.Tx.Query(ctx, `SELECT p.profile_uuid,p.pair_id,p.chrome_root_id,b.bookmark_id,b.path||'.'||b.bookmark_id
 FROM bookmark_sync_pair p JOIN bookmark b ON b.user_id=p.user_id AND b.bookmark_id=p.app_root_bookmark_id
 WHERE p.user_id=$1 AND p.pair_id<>$2 ORDER BY p.profile_uuid COLLATE "C",p.pair_id COLLATE "C"`, owner, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var pairs []domain.Pair
	for rows.Next() {
		var p domain.Pair
		if err := rows.Scan(&p.ProfileUUID, &p.PairID, &p.ChromeRoot, &p.Root, &p.Path); err != nil {
			return nil, err
		}
		pairs = append(pairs, p)
	}
	return pairs, rows.Err()
}

// Plan for the actual array lengths to avoid a generic plan comparing
// each mapping against every submitted Chrome ID.
func (s Store) Conflict(ctx context.Context, owner int64, peers, ids []string) (bool, error) {
	var conflict bool
	err := s.Tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM bookmark_sync_item
 WHERE user_id=$1 AND pair_id=ANY($2::text[]) AND chrome_id=ANY($3::text[]))`, pgx.QueryExecModeExec, owner, peers, ids).Scan(&conflict)
	return conflict, err
}

func (s Store) RemovePair(ctx context.Context, owner int64, id string) error {
	_, err := s.Tx.Exec(ctx, "DELETE FROM bookmark_sync_pair WHERE user_id=$1 AND pair_id=$2", owner, id)
	return err
}

func (s Store) InsertPair(ctx context.Context, owner int64, p domain.Profile, chrome string) error {
	_, err := s.Tx.Exec(ctx, `INSERT INTO bookmark_sync_pair(pair_id,user_id,profile_uuid,chrome_root_id,app_root_bookmark_id,create_time,update_time)
 VALUES($1,$2,$3,$4,$5,$6,$6)`, p.PairID, owner, p.ProfileUUID, chrome, p.Root, time.Now().UnixMilli())
	return err
}

func (s Store) Mappings(ctx context.Context, owner int64, pair string) (map[int64]string, error) {
	rows, err := s.Tx.Query(ctx, `SELECT app_bookmark_id,chrome_id FROM bookmark_sync_item
 WHERE user_id=$1 AND pair_id=$2`, owner, pair)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[int64]string)
	for rows.Next() {
		var id int64
		var chrome string
		if err := rows.Scan(&id, &chrome); err != nil {
			return nil, err
		}
		result[id] = chrome
	}
	return result, rows.Err()
}

func (s Store) SaveMappings(ctx context.Context, owner int64, pair string, remove, ids []int64, chrome []string) error {
	if len(remove) > 0 {
		_, err := s.Tx.Exec(ctx, `DELETE FROM bookmark_sync_item
 WHERE user_id=$1 AND pair_id=$2 AND app_bookmark_id=ANY($3)`, owner, pair, remove)
		if err != nil {
			return err
		}
	}
	if len(ids) == 0 {
		return nil
	}
	_, err := s.Tx.Exec(ctx, `INSERT INTO bookmark_sync_item(user_id,pair_id,app_bookmark_id,chrome_id,create_time)
 SELECT $1,$2,id,cid,$5 FROM unnest($3::bigint[],$4::text[]) AS m(id,cid)`, owner, pair, ids, chrome, time.Now().UnixMilli())
	return err
}

func (s Store) SaveOperation(ctx context.Context, owner int64, pair, id string, acceptedAt int64, result any) (bool, error) {
	tag, err := s.Tx.Exec(ctx, `UPDATE bookmark_sync_pair SET last_operation_id=$3,last_operation_accepted_at=$4,
 last_operation_result=$5,update_time=$4 WHERE user_id=$1 AND pair_id=$2`, owner, pair, id, acceptedAt, result)
	return tag.RowsAffected() == 1, err
}

// A moved pair root keeps its identity. Drop only mappings whose destination
// now lies outside their own root, including descendants of the moved node.
func (s Store) PruneMovedMappings(ctx context.Context, owner, id int64, path string) error {
	_, err := s.Tx.Exec(ctx, `DELETE FROM bookmark_sync_item i USING bookmark_sync_pair p,bookmark root,bookmark b
 WHERE i.user_id=$1 AND p.user_id=i.user_id AND p.pair_id=i.pair_id
 AND root.bookmark_id=p.app_root_bookmark_id AND b.bookmark_id=i.app_bookmark_id
 AND (b.bookmark_id=$2 OR b.path=$3 OR b.path LIKE $3||'.%')
 AND NOT starts_with(b.path||'.',root.path||'.'||root.bookmark_id||'.')`, owner, id, path)
	return err
}
