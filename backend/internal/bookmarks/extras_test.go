package bookmarks

import (
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/FleyX/bookmark/cmd/bookmark/wiring"
	"github.com/FleyX/bookmark/internal/bookmarks/service"
	"github.com/FleyX/bookmark/internal/postgres"
	"github.com/FleyX/bookmark/internal/siteicons"
)

const pngIcon = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="

func TestPostgresExtras(t *testing.T) {
	dsn := os.Getenv("BOOKMARK_TEST_EXTRAS_DB")
	if dsn == "" {
		t.Skip("requires scripts/integration/verify-bookmarks.sh extras")
	}
	if !strings.HasPrefix(dsn, "postgres://postgres:local-only@127.0.0.1:") {
		t.Fatal("requires isolated database")
	}
	ctx := t.Context()
	db, err := postgres.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := wiring.Bookmarks(db)
	var owner int64
	if err = db.QueryRow(ctx, `INSERT INTO users(username,email,create_time,last_login_time)
 VALUES ('extras','extras@test.invalid',0,0) RETURNING user_id`).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	upload := func(html string) error { return s.Import(ctx, owner, "", "test.html", []byte(html)) }
	if err = upload("<dl><dt><h3>partial</h3><dl><dt><a href='" + strings.Repeat("x", 65536) + "'>x</a></dl></dl>"); err == nil {
		t.Fatal("expected import failure")
	}
	if snap, err := s.Snapshot(ctx, owner); err != nil || snap.Version != 0 || len(snap.Tree) != 0 {
		t.Fatal("partial import")
	}
	html := "<dl>" + strings.Repeat("<dt><a href='u' icon='"+pngIcon+"'>测试</a>", 24) + "</dl>"
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			if err := upload(html); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	snap, err := s.Snapshot(ctx, owner)
	if err != nil || snap.Version != 2 || len(snap.Tree[""]) != 24 || snap.Tree[""][0].Icon != siteicons.Inline(pngIcon) {
		t.Fatal("duplicate or missing links", err)
	}
	id := snap.Tree[""][0].ID
	for _, n := range snap.Tree[""] {
		wg.Go(func() {
			if _, err := s.Pin(ctx, owner, n.ID); err != nil && err != service.Error("最多固定20个书签") {
				t.Error(err)
			}
			if err := s.Visit(ctx, owner, id); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	var count, visits int
	if err = db.QueryRow(ctx, "SELECT count(*) FROM pin_bookmark WHERE user_id=$1", owner).Scan(&count); err != nil || count != 20 {
		t.Fatal(count, err)
	}
	if err = db.QueryRow(ctx, "SELECT visit_num FROM bookmark WHERE bookmark_id=$1", id).Scan(&visits); err != nil || visits != 24 {
		t.Fatal(visits, err)
	}
	if _, err = db.Exec(ctx, "DELETE FROM users WHERE user_id=$1", owner); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(ctx, "SELECT count(*) FROM pin_bookmark WHERE user_id=$1", owner).Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
}
