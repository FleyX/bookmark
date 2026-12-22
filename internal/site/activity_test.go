package site

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

type activitySink struct {
	calls  int
	latest map[int64]int64
}

func (s *activitySink) Exec(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	s.calls++
	if s.calls == 1 {
		return pgconn.CommandTag{}, errors.New("temporary failure")
	}
	s.latest = map[int64]int64{}
	for i, id := range args[0].([]int64) {
		s.latest[id] = args[1].([]int64)[i]
	}
	return pgconn.CommandTag{}, nil
}

func TestActivityRetriesLatestVisit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		a := new(Activity)
		sink := new(activitySink)
		go a.Run(ctx, sink)
		synctest.Wait()
		a.Record(1)
		a.Record(2)
		first := time.Now().UnixMilli()
		time.Sleep(5 * time.Minute)
		synctest.Wait()
		if sink.calls != 1 {
			t.Fatal("expected first flush")
		}
		a.Record(1)
		last := time.Now().UnixMilli()
		time.Sleep(5 * time.Minute)
		synctest.Wait()
		if sink.calls != 2 || sink.latest[1] != last || sink.latest[2] != first {
			t.Fatal("lost activity after retry")
		}
		time.Sleep(5 * time.Minute)
		synctest.Wait()
		if sink.calls != 2 {
			t.Fatal("unexpected idle write")
		}
	})
}
