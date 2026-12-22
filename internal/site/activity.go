package site

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

type activityStore interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

// Activity coalesces protected requests per user until the next flush.
type Activity struct {
	mu      sync.Mutex
	pending map[int64]int64
}

func (a *Activity) Record(id int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.pending == nil {
		a.pending = make(map[int64]int64)
	}
	a.pending[id] = time.Now().UnixMilli()
}

func (a *Activity) Run(ctx context.Context, db activityStore) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.Flush(db)
		}
	}
}

func (a *Activity) Flush(db activityStore) {
	a.mu.Lock()
	pending := a.pending
	a.pending = nil
	a.mu.Unlock()
	if len(pending) == 0 {
		return
	}
	ids, dates := make([]int64, 0, len(pending)), make([]int64, 0, len(pending))
	for id, ms := range pending {
		ids = append(ids, id)
		dates = append(dates, ms)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := db.Exec(ctx, `UPDATE users SET last_active_time=greatest(last_active_time,to_timestamp(v.ms/1000.0)::timestamp)
 FROM unnest($1::bigint[],$2::bigint[]) v(id,ms) WHERE user_id=v.id`, ids, dates)
	if err != nil {
		log.Print("用户活动写入失败")
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.pending == nil {
			a.pending = pending
			return
		}
		for id, ms := range pending {
			a.pending[id] = max(ms, a.pending[id])
		}
	}
}
