package site

import (
	"context"
	"log"
	"sync"
	"time"
)

type activityStore interface {
	SaveActivity(context.Context, map[int64]int64) error
}

func NewActivity(store activityStore) *Activity { return &Activity{store: store} }

// Activity coalesces protected requests per user until the next flush.
type Activity struct {
	store   activityStore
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

func (a *Activity) Run(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.Flush()
		}
	}
}

func (a *Activity) Flush() {
	a.mu.Lock()
	pending := a.pending
	a.pending = nil
	a.mu.Unlock()
	if len(pending) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := a.store.SaveActivity(ctx, pending)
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
