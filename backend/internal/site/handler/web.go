package handler

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/FleyX/bookmark"
	"github.com/FleyX/bookmark/internal/site"
)

func RegisterWeb(mux *http.ServeMux, web, plugin fs.FS, release bookmark.Release, host string) error {
	archive, err := site.PluginZIP(plugin, host)
	if err != nil {
		return err
	}
	mux.HandleFunc("GET /static/bookmarkBrowserPlugin.zip", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/zip")
		http.ServeContent(w, r, "bookmarkBrowserPlugin.zip", time.Time{}, bytes.NewReader(archive))
	})
	mux.HandleFunc("GET /static/version.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(release)
	})
	// Only client routes fall back to the SPA. Never list directories or
	// serve index.html for missing uploads, API methods or asset chunks.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		prefix, _, _ := strings.Cut(name, "/")
		if prefix == "files" || prefix == "bookmark" || (r.Method != "GET" && r.Method != "HEAD") {
			http.NotFound(w, r)
			return
		}
		if prefix != "assets" && prefix != "static" && path.Ext(name) == "" {
			name = "index.html"
		}
		info, err := fs.Stat(web, name)
		if err != nil || !info.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeFileFS(w, r, web, name)
	})
	return nil
}
