package pairing

import (
	"context"

	"github.com/jackc/pgx/v5"
)

type Sync struct{ Tx pgx.Tx }

func (s Sync) Pair(ctx context.Context, owner, folder int64) error {
	_, err := s.Tx.Exec(ctx, `INSERT INTO bookmark_sync_pair(pair_id,user_id,profile_uuid,chrome_root_id,app_root_bookmark_id,create_time,update_time)
 VALUES ('test-pair',$1,'test-profile','1',$2,0,0)`, owner, folder)
	return err
}
