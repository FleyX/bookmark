package siteicons

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"net/url"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/FleyX/bookmark/internal/siteicons/domain"
	"github.com/FleyX/bookmark/internal/siteicons/repository"
)

type fixtureImage []byte

func (data fixtureImage) Download(_ context.Context, u *url.URL, _ int64) ([]byte, *url.URL) {
	if u.Path == "/favicon.ico" {
		return data, u
	}
	return nil, u
}

func TestCacheWriteFailureAndRefresh(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := root.WriteFile("site-icons", nil, 0600); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	worker := Worker{Cache: repository.Cache{Root: root}, Downloader: fixtureImage(buf.Bytes())}
	const host, target = "example.test", "https://example.test/page"
	if icon := worker.icon(t.Context(), host, target); Display(0, icon) != Default || Display(1, icon) != "" {
		t.Fatal("failed write published icon", icon)
	}
	if err := root.Remove("site-icons"); err != nil {
		t.Fatal(err)
	}
	path := worker.icon(t.Context(), host, target)
	if !strings.HasPrefix(path, "/files/public/site-icons/") || worker.Cache.Lookup(host) != path {
		t.Fatal("refresh failed", path)
	}
}

type retryQueue struct {
	pending bool
	ready   time.Time
	version int
}

func (q *retryQueue) LockOwner(context.Context, int64) (bool, error) { return true, nil }
func (q *retryQueue) Complete(_ context.Context, owner int64, items []domain.Task, icon string) (bool, error) {
	if time.Now().Before(q.ready) {
		return false, errors.New("unavailable")
	}
	if owner != 2 || len(items) != 1 || items[0].ID != 1 || icon != "" {
		return false, errors.New("unexpected result")
	}
	q.pending = false
	return true, nil
}
func (q *retryQueue) BumpVersion(context.Context, int64) error { q.version++; return nil }

func (q *retryQueue) Pending(context.Context) ([]domain.Task, error) {
	if q.pending {
		return []domain.Task{{ID: 1, Owner: 2, Target: "about:blank"}}, nil
	}
	return nil, nil
}

func TestWorkerRetriesTransactionAndStops(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := &retryQueue{pending: true, ready: time.Now().Add(time.Second)}
		w := Worker{Queue: q, Transaction: func(_ context.Context, work func(Writer) error) error { return work(q) }}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan struct{})
		go func() { defer close(done); w.Run(ctx) }()
		synctest.Wait()
		time.Sleep(time.Second)
		synctest.Wait()
		if q.pending || q.version != 0 {
			t.Fatal("retry lost task or changed version for missing icon")
		}
		cancel()
		synctest.Wait()
		select {
		case <-done:
		default:
			t.Fatal("worker still running")
		}
	})
}
