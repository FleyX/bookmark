package siteicons_test

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/FleyX/bookmark/cmd/bookmark/wiring"
	accounts "github.com/FleyX/bookmark/internal/accounts/service"
	"github.com/FleyX/bookmark/internal/api"
	bookmarks "github.com/FleyX/bookmark/internal/bookmarks/service"
	"github.com/FleyX/bookmark/internal/postgres"
	"github.com/FleyX/bookmark/internal/siteicons"
	iconremote "github.com/FleyX/bookmark/internal/siteicons/remote"
	iconrepo "github.com/FleyX/bookmark/internal/siteicons/repository"
	"github.com/jackc/pgx/v5"
)

type iconAccounts struct{ api.AccountHandler }

func (iconAccounts) Authenticate(_ context.Context, token string) (*accounts.User, error) {
	return &accounts.User{ID: 1, Admin: token == "admin"}, nil
}

func TestPostgresIcons(t *testing.T) {
	dsn := os.Getenv("BOOKMARK_TEST_ICON_DB")
	if dsn == "" {
		t.Skip("requires scripts/integration/verify-bookmarks.sh icons")
	}
	if !strings.HasPrefix(dsn, "postgres://postgres:local-only@127.0.0.1:") {
		t.Fatal("requires matrix container")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	db, err := postgres.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := postgres.Initialize(ctx, db); err != nil {
		t.Fatal(err)
	}
	files, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer files.Close()
	s := wiring.Bookmarks(db)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO users(username,email,create_time,last_login_time) VALUES ('one','one@test.invalid',0,0),('two','two@test.invalid',0,0)`)
	add := func(owner int64, target string) bookmarks.Node {
		t.Helper()
		kind, path, name := 0, "", "icon"
		limit, stop := context.WithTimeout(ctx, time.Second)
		defer stop()
		n, err := s.Add(limit, owner, bookmarks.Input{Path: &path, Type: &kind, Name: &name, URL: &target})
		if err != nil || n.Icon != siteicons.Default {
			t.Fatal(n, err)
		}
		return n
	}
	drain := func() {
		t.Helper()
		for {
			var pending int
			if err := db.QueryRow(ctx, "SELECT count(*) FROM bookmark WHERE icon_pending").Scan(&pending); err != nil {
				t.Fatal(err)
			}
			if pending == 0 {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	start := func(allow bool) func() {
		job, stop := context.WithCancel(ctx)
		var wg sync.WaitGroup
		worker := siteicons.Worker{
			Queue:       iconrepo.Queue{Pool: db},
			Transaction: postgres.NewTransaction(db, func(tx pgx.Tx) siteicons.Writer { return iconrepo.Writer{Tx: tx} }),
			Cache:       iconrepo.Cache{Root: files},
			Downloader:  iconremote.NewClient(allow),
		}
		wg.Go(func() { worker.Run(job) })
		return func() { stop(); wg.Wait() }
	}
	var hits atomic.Int32
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path == "/favicon.ico" {
			png.Encode(w, image.NewRGBA(image.Rect(0, 0, 2, 2)))
		}
	}))
	defer good.Close()
	// Import a previously exported placeholder. It must still be eligible for
	// discovery, and both Pin and popular lists must track the replacement.
	exported := fmt.Sprintf(`<dl><dt><a href="%s" icon="%s">回导</a></dl>`, good.URL, siteicons.Default)
	if err := s.Import(ctx, 1, "", "icons.html", []byte(exported)); err != nil {
		t.Fatal(err)
	}
	root := ""
	list, err := s.List(ctx, 1, &root)
	if err != nil || len(list) != 1 || list[0].Icon != siteicons.Default {
		t.Fatal(list, err)
	}
	if _, err := s.Pin(ctx, 1, list[0].ID); err != nil {
		t.Fatal(err)
	}
	checkHome := func(want string) {
		t.Helper()
		home, err := s.Home(ctx, 1)
		if err != nil || len(home) != 1 || home[0].Icon != want {
			t.Fatal(home, err)
		}
		popular, err := s.Popular(ctx, 1)
		if err != nil || len(popular) != 1 || popular[0].Icon != want {
			t.Fatal(popular, err)
		}
	}
	checkHome(siteicons.Default)
	b := add(2, good.URL)
	stop := start(false)
	defer stop()
	drain()
	stop()
	if hits.Load() != 0 {
		t.Fatal("private request escaped")
	}
	handler := api.API{Bookmarks: s, Accounts: iconAccounts{}}
	refresh := func(path, token string, code int) {
		t.Helper()
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/bookmark/api"+path+"?userId=2", nil)
		req.Header.Set("jwt-token", token)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		var result api.Result
		if err := json.Unmarshal(res.Body.Bytes(), &result); err != nil || result.Code != code || result.Data != nil {
			t.Fatal(res.Body.String(), err)
		}
	}
	refresh("/bookmark/updateCurrentUserIcon", "", -1)
	refresh("/user/updateAllUserIcon", "user", -3)
	refresh("/bookmark/updateCurrentUserIcon", "user", 1)
	stop = start(true)
	defer stop()
	drain()
	stop()
	first, err := s.Snapshot(ctx, 1)
	if err != nil || first.Version != 2 || !strings.HasPrefix(first.Tree[""][0].Icon, "/files/public/site-icons/") {
		t.Fatal(first, err)
	}
	checkHome(first.Tree[""][0].Icon)
	other, err := s.Snapshot(ctx, 2)
	if err != nil || other.Version != 1 || other.Tree[""][0].Icon != siteicons.Default {
		t.Fatal(b, other, err)
	}
	add(2, good.URL+"/also")
	// Site maintenance includes disabled accounts. Their login remains blocked.
	exec("UPDATE users SET status=0 WHERE user_id=2")
	refresh("/user/updateAllUserIcon", "admin", 1)
	stop = start(true)
	defer stop()
	drain()
	stop()
	exec("UPDATE users SET status=1 WHERE user_id=2")
	other, err = s.Snapshot(ctx, 2)
	if err != nil || other.Version != 3 || other.Tree[""][1].Icon != first.Tree[""][0].Icon || other.Tree[""][0].Icon != first.Tree[""][0].Icon || hits.Load() != 2 {
		t.Fatal(other, err, hits.Load())
	}

	// Hold all four network slots, edit an in-flight URL, and supply another
	// icon concurrently. Neither update may be overwritten by the old result.
	entered := make(chan int, 8)
	release := make(chan struct{})
	var active, peak atomic.Int32
	var nodes []bookmarks.Node
	for i := range 8 {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/favicon.ico" {
				png.Encode(w, image.NewRGBA(image.Rect(0, 0, 2, 2)))
				return
			}
			n := active.Add(1)
			defer active.Add(-1)
			for p := peak.Load(); p < n && !peak.CompareAndSwap(p, n); p = peak.Load() {
			}
			entered <- i
			select {
			case <-release:
			case <-r.Context().Done():
			}
		}))
		defer server.Close()
		nodes = append(nodes, add(1, server.URL))
	}
	stop = start(true)
	defer stop()
	next := func() bookmarks.Node {
		select {
		case i := <-entered:
			return nodes[i]
		case <-ctx.Done():
			t.Fatal(ctx.Err())
			return bookmarks.Node{}
		}
	}
	stale, existing := next(), next()
	next()
	next()
	kind, replacement := 0, "about:blank"
	if _, err := s.Update(ctx, 1, bookmarks.Input{BookmarkID: stale.ID, Type: &kind, URL: &replacement}); err != nil {
		t.Fatal(err)
	}
	exec("UPDATE bookmark SET icon='/files/public/existing.png' WHERE bookmark_id=$1", existing.ID)
	// Each failure is saved while the workers are still blocked.
	for _, mode := range []string{"large", "invalid", "absent", "failure", "slow"} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch mode {
			case "large":
				fmt.Fprint(w, strings.Repeat("x", 1<<20+1))
			case "invalid":
				fmt.Fprint(w, "<svg/>")
			case "absent":
				http.NotFound(w, r)
			case "slow":
				<-r.Context().Done()
			}
		}))
		if mode == "failure" {
			server.Close()
		} else {
			t.Cleanup(server.Close)
		}
		add(1, server.URL)
	}
	close(release)
	drain()
	if peak.Load() != 4 {
		t.Fatal("concurrency", peak.Load())
	}
	snap, err := s.Snapshot(ctx, 1)
	if err != nil || snap.Version != 2+8+1+5+6 {
		t.Fatal(snap.Version, err)
	}
	for _, n := range snap.Tree[""] {
		switch {
		case n.ID == stale.ID || n.ID > nodes[7].ID:
			if n.Icon != siteicons.Default {
				t.Fatal(n)
			}
		case n.ID == existing.ID:
			if n.Icon != "/files/public/existing.png" {
				t.Fatal(n)
			}
		default:
			if n.Icon == siteicons.Default {
				t.Fatal(n)
			}
		}
	}
}
