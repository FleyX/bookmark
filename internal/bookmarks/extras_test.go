package bookmarks

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/FleyX/bookmark/internal/postgres"
	"github.com/FleyX/bookmark/internal/siteicons"
)

const pngIcon = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="

func TestHTMLImport(t *testing.T) {
	for _, bad := range []string{
		"garbage",
		"<dl></dl>",
		"<dl><dt><a href='a'>a</a>",
		"<dl><dt><a href='a'>a</a><dt><a>b</a></dl>",
		"<dl><dt><h3>broken</h3></dl>",
		"<dl><dt><a href='u'>unclosed</dl>",
		"<dl><dt><a href='u'>first</a><dt><div>bad</div></dl>",
		strings.Repeat("<dl><dt><h3>x</h3>", 252) + "<dl></dl>" + strings.Repeat("</dl>", 252),
	} {
		if _, err := readHTML([]byte(bad)); err != invalidHTML {
			t.Errorf("invalid input accepted: %.60s", bad)
		}
	}
	name := strings.Repeat("🐋", 2000)
	makeHTML := func(title string) []byte {
		return []byte(`<dl><dt><a href="u" add_date="123" ICON="` + pngIcon + `">` + title + `</a></dl>`)
	}
	nodes, err := readHTML(makeHTML(name))
	if err != nil || len(nodes) != 1 || nodes[0].name != name || nodes[0].added != 123000 || nodes[0].icon == "" || nodes[0].icon != siteicons.Inline(pngIcon) {
		t.Fatalf("wrong link: %v", err)
	}
	if _, err = readHTML(makeHTML(name + "x")); err != Error("书签名称超过 2000 个字符") {
		t.Fatal(err)
	}
	for _, icon := range []string{
		"https://example.invalid/a.png",
		"/static/img/default-website-icon.svg",
		"/files/public/favicon/../bad.png",
		"/files/public/favicon/%2e%2e/bad.png",
		"data:image/svg+xml;base64,PHN2Zy8+",
		"data:image/png;base64,PHN2Zy8+",
		pngIcon[:50],
		strings.Replace(pngIcon, "image/png", "image/jpeg", 1),
	} {
		if importedIcon(icon) != "" {
			t.Errorf("accepted %s", icon)
		}
	}
	for _, local := range []string{"/files/public/favicon/ex/example.invalid.png", "/files/public/site-icons/abc.png"} {
		if importedIcon(local) != local {
			t.Fatal("lost local favicon")
		}
	}
}

func TestOneEnvRejectsInvalidBackups(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	for i, stmt := range []string{
		"CREATE VIEW on_links AS SELECT 1 fid,'a' title,'b' url,0 add_time",
		"CREATE TABLE on_links(fid,title,url,add_time); INSERT INTO on_links VALUES(42,'a','b',0)",
		"CREATE TABLE on_links(fid,title,url,add_time GENERATED ALWAYS AS (0))",
	} {
		file := filepath.Join(dir, fmt.Sprintf("sample%d.db3", i))
		db, err := sql.Open("sqlite", file)
		if err != nil {
			t.Fatal(err)
		}
		_, err = db.Exec("CREATE TABLE on_categorys(id,name,add_time);" + stmt)
		if err != nil {
			t.Fatal(err)
		}
		if err = db.Close(); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = readOneEnv(t.Context(), data); err == nil {
			t.Fatal("accepted invalid backup")
		}
		if err = os.Remove(file); err != nil {
			t.Fatal(err)
		}
		if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
			t.Fatal("temporary backup was not removed")
		}
	}
}

func TestPostgresExtras(t *testing.T) {
	dsn := os.Getenv("BOOKMARK_TEST_EXTRAS_DB")
	if dsn == "" {
		t.Skip("requires scripts/verify-bookmark-extras.sh")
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
	s := Service{DB: db}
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
			if _, err := s.Pin(ctx, owner, n.ID); err != nil && err != Error("最多固定20个书签") {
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
