package handler

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Serve only files under the public root, including migrated uploads.
// Never expose directory listings or follow links outside that root.
func Public(root *os.Root) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/files/public/")
		if !filepath.IsLocal(name) || path.Clean(name) != name || strings.HasPrefix(name, ".") || strings.Contains(name, "/.") {
			http.NotFound(w, r)
			return
		}
		// Match the old site's disable_symlinks policy even for aliases of
		// private dotfiles or directories inside the public root.
		for part := name; part != "."; part = path.Dir(part) {
			info, err := root.Lstat(part)
			if err != nil || (part == name && !info.Mode().IsRegular()) || (part != name && !info.IsDir()) {
				http.NotFound(w, r)
				return
			}
		}
		f, err := root.Open(name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil || !info.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
		http.ServeContent(w, r, name, info.ModTime(), f)
	}
}
