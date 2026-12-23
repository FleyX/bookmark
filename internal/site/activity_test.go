package site

import (
	"context"
	"errors"
	"maps"
	"testing"
	"testing/synctest"
	"time"
)

type activitySink struct {
	calls       int
	duringWrite func()
	latest      map[int64]int64
}

func (s *activitySink) SaveActivity(_ context.Context, visits map[int64]int64) error {
	s.calls++
	if s.calls == 1 {
		if s.duringWrite != nil {
			s.duringWrite()
		}
		return errors.New("temporary failure")
	}
	s.latest = visits
	return nil
}

func TestActivityRetriesLatestVisit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		sink := new(activitySink)
		a := NewActivity(sink)
		go a.Run(ctx)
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

func TestActivityMergesConcurrentVisitsBeforeShutdownFlush(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sink := new(activitySink)
		a := NewActivity(sink)
		sink.duringWrite = func() { a.Record(1); a.Record(3) }
		ctx, cancel := context.WithCancel(t.Context())
		go a.Run(ctx)
		synctest.Wait()
		a.Record(1)
		a.Record(2)
		first := time.Now().UnixMilli()

		time.Sleep(5 * time.Minute)
		synctest.Wait()
		last := time.Now().UnixMilli()
		cancel()
		synctest.Wait()
		a.Flush()
		if !maps.Equal(sink.latest, map[int64]int64{1: last, 2: first, 3: last}) {
			t.Fatal(sink.latest)
		}
	})
}
