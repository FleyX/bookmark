package handler

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/FleyX/bookmark"
	"github.com/FleyX/bookmark/internal/site/repository"
)

func TestIntegratedWeb(t *testing.T) {
	web := fstest.MapFS{
		"index.html":                       {Data: []byte("app")},
		"assets/app-C21jwp-K.js":           {Data: []byte("console.log('loaded')")},
		"assets/app-Be_H01XS.css":          {Data: []byte("body { color: red }")},
		"static/app-C21jwp-K.js":           {Data: []byte("js")},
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
	for _, route := range []string{"/", "/public/login", "/manage/sso/auth", "/admin/user"} {
		if w := get(route, 200); w.Body.String() != "app" || w.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("missing SPA on %s", route)
		}
	}
	for _, route := range []string{"/files/private", "/assets/", "/static/", "/assets/missing.js", "/plugin/manifest.json", "/bookmark/api/unknown"} {
		get(route, 404)
	}
	for _, route := range []string{"/assets/_app.js", "/static/app-C21jwp-K.js"} {
		if w := get(route, 200); w.Body.String() != "js" || w.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("invalid unversioned response on %s", route)
		}
	}
	for _, name := range []string{"assets/app-C21jwp-K.js", "assets/app-Be_H01XS.css"} {
		t.Run(name, func(t *testing.T) {
			checkAssetEncoding(t, mux, "/"+name, web[name].Data)
		})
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

func checkAssetEncoding(t *testing.T, mux *http.ServeMux, route string, original []byte) {
	t.Helper()
	for _, tc := range []struct {
		accept   []string
		encoding string
	}{
		{nil, ""},
		{[]string{"br, deflate"}, ""},
		{[]string{"gzip;q=0, *;q=1"}, ""},
		{[]string{"gzip;q=0.5, identity;q=1"}, ""},
		{[]string{"br, gzip, deflate"}, "gzip"},
		{[]string{"br", "GZip; Q=0.5"}, "gzip"},
		{[]string{"*;q=0.8"}, "gzip"},
	} {
		r := httptest.NewRequest("GET", route, nil)
		r.Header["Accept-Encoding"] = tc.accept
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		h := w.Header()
		if w.Code != 200 || h.Get("Vary") != "Accept-Encoding" || h.Get("Content-Encoding") != tc.encoding ||
			h.Get("Cache-Control") != "public, max-age=31536000, immutable" ||
			h.Get("Content-Length") != strconv.Itoa(w.Body.Len()) {
			t.Fatalf("accept %v: %d %v", tc.accept, w.Code, h)
		}
		var body io.Reader = w.Body
		if tc.encoding == "gzip" {
			reader, err := gzip.NewReader(body)
			if err != nil {
				t.Fatal(err)
			}
			defer reader.Close()
			body = reader
		}
		if data, err := io.ReadAll(body); err != nil || !bytes.Equal(data, original) {
			t.Fatalf("accept %v: decoded %q, err %v", tc.accept, data, err)
		}
	}
}

func TestCompressedAssetHeadAndRange(t *testing.T) {
	web := fstest.MapFS{"assets/index-C21jwp-K.js": {Data: []byte("console.log('ok')")}}
	mux := http.NewServeMux()
	if err := RegisterWeb(mux, web, fstest.MapFS{}, bookmark.Release{}, "https://site.test"); err != nil {
		t.Fatal(err)
	}
	request := func(method, byteRange string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/assets/index-C21jwp-K.js", nil)
		r.Header.Set("Accept-Encoding", "gzip")
		if byteRange != "" {
			r.Header.Set("Range", byteRange)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	full := request("GET", "")
	head := request("HEAD", "")
	if head.Code != 200 || head.Body.Len() != 0 || head.Header().Get("Content-Encoding") != "gzip" ||
		head.Header().Get("Content-Length") != strconv.Itoa(full.Body.Len()) {
		t.Fatalf("unexpected HEAD response: %d %v", head.Code, head.Header())
	}
	part := request("GET", "bytes=0-1")
	if part.Code != 206 || part.Header().Get("Content-Length") != "2" || !bytes.Equal(part.Body.Bytes(), full.Body.Bytes()[:2]) {
		t.Fatalf("unexpected range response: %d %v", part.Code, part.Header())
	}
}

func TestPublicBoundary(t *testing.T) {
	dir := t.TempDir()
	root, err := repository.OpenFiles(dir)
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
	if root, err := repository.OpenFiles(dir); err == nil {
		root.Close()
		t.Fatal("followed a symlink to private uploads")
	}
}
