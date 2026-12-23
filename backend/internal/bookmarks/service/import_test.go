package service

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
		if _, err := readHTML([]byte(bad), siteicons.Inline); err != invalidHTML {
			t.Errorf("invalid input accepted: %.60s", bad)
		}
	}
	name := strings.Repeat("🐋", 2000)
	makeHTML := func(title string) []byte {
		return []byte(`<dl><dt><a href="u" add_date="123" ICON="` + pngIcon + `">` + title + `</a></dl>`)
	}
	nodes, err := readHTML(makeHTML(name), siteicons.Inline)
	if err != nil || len(nodes) != 1 || nodes[0].Name != name || nodes[0].added != 123000 || nodes[0].icon == "" || nodes[0].icon != siteicons.Inline(pngIcon) {
		t.Fatalf("wrong link: %v", err)
	}
	if _, err = readHTML(makeHTML(name+"x"), siteicons.Inline); err != Error("书签名称超过 2000 个字符") {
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
		if importedIcon(icon, siteicons.Inline) != "" {
			t.Errorf("accepted %s", icon)
		}
	}
	for _, local := range []string{"/files/public/favicon/ex/example.invalid.png", "/files/public/site-icons/abc.png"} {
		if importedIcon(local, siteicons.Inline) != local {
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
