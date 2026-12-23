package siteicons

import (
	"context"
	"log"
	"net/url"
	"sync"
	"time"

	"github.com/FleyX/bookmark/internal/siteicons/domain"
)

const workers = 4

type Queue interface {
	Pending(context.Context) ([]domain.Task, error)
}

type Writer interface {
	LockOwner(context.Context, int64) (bool, error)
	Complete(context.Context, int64, []domain.Task, string) (bool, error)
	BumpVersion(context.Context, int64) error
}

type Cache interface {
	Lookup(host string) string
	Publish(host string, data []byte) (string, error)
}

type Worker struct {
	Queue       Queue
	Transaction func(context.Context, func(Writer) error) error
	Cache       Cache
	Downloader  Downloader
}

func (s Worker) Run(ctx context.Context) {
	for ctx.Err() == nil {
		count, err := s.batch(ctx)
		if err != nil && ctx.Err() == nil {
			log.Print("网站图标任务处理失败，稍后重试")
		}
		if err == nil && count > 0 {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

// Fetch once per authority per batch. The queue lives in PostgreSQL, so a
// restart needs no replay and large imports never create unbounded goroutines.
func (s Worker) batch(ctx context.Context) (int, error) {
	tasks, err := s.Queue.Pending(ctx)
	if err != nil || len(tasks) == 0 {
		return 0, err
	}
	groups := map[string][]domain.Task{}
	for _, t := range tasks {
		key := t.Host()
		groups[key] = append(groups[key], t)
	}
	queue := make(chan string, len(groups))
	for host := range groups {
		queue <- host
	}
	close(queue)
	var wg sync.WaitGroup
	failures := make(chan error, workers)
	for range min(workers, len(groups)) {
		wg.Go(func() {
			for host := range queue {
				group := groups[host]
				icon := ""
				if host != "" {
					icon = s.icon(ctx, host, group[0].Target)
				}
				owners := make(map[int64][]domain.Task)
				for _, t := range group {
					owners[t.Owner] = append(owners[t.Owner], t)
				}
				for owner, items := range owners {
					if err := s.finish(ctx, owner, items, icon); err != nil {
						failures <- err
						return
					}
				}
			}
		})
	}
	wg.Wait()
	close(failures)
	return len(tasks), <-failures
}

func (s Worker) icon(ctx context.Context, host, target string) string {
	if path := s.Cache.Lookup(host); path != "" {
		return path
	}
	u, _ := url.Parse(target)
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	data := discover(ctx, s.Downloader, u)
	if len(data) == 0 {
		return ""
	}
	path, err := s.Cache.Publish(host, data)
	if err != nil {
		return ""
	}
	return path
}

// Lock in the same order as other tree writers. Never hold a database
// connection while waiting on a remote host.
func (s Worker) finish(ctx context.Context, owner int64, items []domain.Task, icon string) error {
	return s.Transaction(ctx, func(w Writer) error {
		ok, err := w.LockOwner(ctx, owner)
		if err != nil || !ok {
			return err
		}
		changed, err := w.Complete(ctx, owner, items, icon)
		if err != nil || !changed || icon == "" {
			return err
		}
		return w.BumpVersion(ctx, owner)
	})
}
