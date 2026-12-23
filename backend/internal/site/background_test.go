package site_test

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/FleyX/bookmark/internal/site"
	"github.com/FleyX/bookmark/internal/site/handler"
	"github.com/FleyX/bookmark/internal/site/remote"
	"github.com/FleyX/bookmark/internal/site/repository"
)

func TestBackgroundRefresh(t *testing.T) {
	root, err := repository.OpenFiles(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, tc := range []struct {
		metadata, image string
		status          int
		want            string
		ok              bool
	}{
		{`{"images":[{"url":"/picture"}]}`, "first", 200, "first", true},
		{`{"images":[]}`, "", 200, "first", false},
		{`{"images":[{"url":"https://example.invalid/picture"}]}`, "", 200, "first", false},
		{`{"images":[{"url":"/picture"}]}`, "unavailable", 503, "first", false},
		{`{"images":[{"url":"/picture"}]}`, "", 200, "first", false},
		{`{"images":[{"url":"/picture"}]}`, "updated", 200, "updated", true},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.RequestURI() {
			case "/HPImageArchive.aspx?format=js&idx=0&n=1":
				fmt.Fprint(w, tc.metadata)
			case "/picture":
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.image)
			default:
				t.Error("unexpected URL", r.URL)
				http.NotFound(w, r)
			}
		}))
		err := (site.BackgroundJob{Fetch: remote.Background(server.URL), Save: repository.Files{Root: root}.SaveBackground}).Refresh(t.Context())
		server.Close()
		if (err == nil) != tc.ok {
			t.Errorf("unexpected refresh result: %v", err)
		}
		w := httptest.NewRecorder()
		handler.Public(root)(w, httptest.NewRequest("GET", site.Background, nil))
		if w.Code != 200 || w.Body.String() != tc.want {
			t.Fatalf("background: %d %q", w.Code, w.Body.String())
		}
	}
}

func TestBackgroundInterruptedWriteAndShutdown(t *testing.T) {
	root, err := repository.OpenFiles(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	files := repository.Files{Root: root}
	if err := files.SaveBackground(strings.NewReader("old")); err != nil {
		t.Fatal(err)
	}
	broken := io.MultiReader(strings.NewReader("partial"), iotest.ErrReader(io.ErrUnexpectedEOF))
	if err := files.SaveBackground(broken); err == nil {
		t.Fatal("published incomplete download")
	}
	if data, err := root.ReadFile("bing.jpg"); err != nil || string(data) != "old" {
		t.Fatal(string(data), err)
	}
	if entries, err := fs.ReadDir(root.FS(), "."); err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}

	started := make(chan struct{})
	job := site.BackgroundJob{
		Fetch: func(ctx context.Context, _ string) (io.ReadCloser, error) {
			close(started)
			<-ctx.Done()
			return nil, ctx.Err()
		},
		Save: files.SaveBackground,
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); job.Run(ctx) }()
	<-started
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("background download ignored shutdown")
	}
}
