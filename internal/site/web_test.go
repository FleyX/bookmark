package site

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/FleyX/bookmark"
)

func TestSiteOrigin(t *testing.T) {
	for input, want := range map[string]string{
		"https://EXAMPLE.org:443/":       "https://example.org",
		"http://localhost:080":           "http://localhost",
		"http://127.0.0.1:4531":          "http://127.0.0.1:4531",
		"https://[0:0:0:0:0:0:0:1]:9443": "https://[::1]:9443",
		"https://例子.测试":                  "https://xn--fsqu00a.xn--0zwm56d",
	} {
		if got, err := siteOrigin(input); err != nil || got != want {
			t.Errorf("%s: got %q, %v", input, got, err)
		}
	}
	for _, input := range []string{"", "ftp://test", "https://", "https://test/a", "https://*.test", "https://test:65536",
		"https://user:secret@test", "https://test?", "https://test#", "https://test%2f", "https://test\".com", "http://[bad]"} {
		if _, err := siteOrigin(input); err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("expected sanitized error for %q", input)
		}
	}
}

func TestIntegratedWeb(t *testing.T) {
	web := fstest.MapFS{
		"index.html":                       {Data: []byte("app")},
		"assets/_app.js":                   {Data: []byte("js")},
		"static/version.json":              {Data: []byte("stale")},
		"static/bookmarkBrowserPlugin.zip": {Data: []byte("stale")},
	}
	plugin := fstest.MapFS{
		"manifest.json":       {Data: []byte(`{"host_permissions":["https://bookmark.invalid/*"]}`)},
		"static/js/config.js": {Data: []byte(`var bookmarkHost = "https://bookmark.invalid";`)},
		"popup/index.js":      {Data: []byte("unchanged")},
	}
	release := bookmark.Release{AppVersion: "1.6.0", PluginVersion: "1.2.0"}
	mux := http.NewServeMux()
	if err := RegisterWeb(mux, web, plugin, release, "https://site.test:9443/"); err != nil {
		t.Fatal(err)
	}
	get := func(route string, code int) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "http://untrusted.test"+route, nil)
		r.Header.Set("X-Forwarded-Host", "untrusted.test")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != code {
			t.Errorf("%s: got %d, want %d", route, w.Code, code)
		}
		return w
	}
	for _, route := range []string{"/", "/public/login", "/manage/sso/auth", "/noHead/addBookmark?url=https://example.org", "/admin/user"} {
		if get(route, 200).Body.String() != "app" {
			t.Errorf("missing SPA on %s", route)
		}
	}
	for _, route := range []string{"/files/private", "/assets/", "/static/", "/assets/missing.js", "/plugin/manifest.json", "/bookmark/api/unknown"} {
		get(route, 404)
	}
	if get("/assets/_app.js", 200).Body.String() != "js" {
		t.Error("missing JS")
	}
	v := get("/static/version.json", 200)
	var got bookmark.Release
	if json.Unmarshal(v.Body.Bytes(), &got) != nil || got != release || v.Header().Get("Cache-Control") != "no-store" || v.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Error("invalid version response")
	}
	w := get("/static/bookmarkBrowserPlugin.zip", 200)
	if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Content-Type") != "application/zip" {
		t.Error("invalid ZIP response")
	}
	z, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil || len(z.File) != len(plugin) {
		t.Fatalf("invalid archive: %v", err)
	}
	for name, src := range plugin {
		f, err := z.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(f)
		f.Close()
		if err != nil || string(content) != strings.ReplaceAll(string(src.Data), "https://bookmark.invalid", "https://site.test:9443") {
			t.Errorf("unexpected ZIP content for %s", name)
		}
	}
}

func TestPublicBoundary(t *testing.T) {
	dir := t.TempDir()
	root, err := OpenFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := os.WriteFile(filepath.Join(dir, "files", "secret"), []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile(".hidden", []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := root.Symlink("../secret", "escape"); err != nil {
		t.Fatal(err)
	}
	if err := root.Symlink(".hidden", "alias"); err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{"", ".hidden", "escape", "alias", "%2e%2e/secret", "a%2f..%2f.hidden"} {
		w := httptest.NewRecorder()
		Public(root)(w, httptest.NewRequest("GET", "/files/public/"+route, nil))
		if w.Code != 404 {
			t.Errorf("unexpected access to %s", route)
		}
	}
}

func TestPublicRootCannotPointAtPrivateDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "files", "private"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("private", filepath.Join(dir, "files", "public")); err != nil {
		t.Fatal(err)
	}
	if root, err := OpenFiles(dir); err == nil {
		root.Close()
		t.Fatal("followed a symlink to private uploads")
	}
}
