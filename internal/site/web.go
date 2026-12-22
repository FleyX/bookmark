package site

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/FleyX/bookmark"
	"golang.org/x/net/idna"
)

// The configured origin is also a Chrome host permission. Never derive it
// from the request Host or forwarded headers.
func siteOrigin(raw string) (string, error) {
	invalid := errors.New("BOOKMARK_HOST 必须为 HTTP(S) 站点地址，可含端口，不能含路径、凭据或通配符")
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil ||
		u.Hostname() == "" || strings.ContainsAny(raw, "?#%*") || (u.Path != "" && u.Path != "/") {
		return "", invalid
	}
	host := u.Hostname()
	if strings.HasPrefix(u.Host, "[") {
		ip, err := netip.ParseAddr(host)
		if err != nil || !ip.Is6() {
			return "", invalid
		}
		host = "[" + ip.String() + "]"
	} else {
		host, err = idna.Lookup.ToASCII(host)
		if err != nil || host == "" {
			return "", invalid
		}
	}
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil {
			return "", invalid
		}
		if !(n == 80 && u.Scheme == "http" || n == 443 && u.Scheme == "https") {
			host += ":" + strconv.Itoa(int(n))
		}
	}
	return u.Scheme + "://" + host, nil
}

// The standard packer already injected the release version and formatted
// both files. Replace only its reserved origin, once per process.
func pluginZIP(plugin fs.FS, origin string) ([]byte, error) {
	const placeholder = "https://bookmark.invalid"
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	err := fs.WalkDir(plugin, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(plugin, name)
		if err != nil {
			return err
		}
		if name == "manifest.json" || name == "static/js/config.js" {
			if !bytes.Contains(data, []byte(placeholder)) {
				return errors.New("插件缺少本站地址占位符")
			}
			data = bytes.ReplaceAll(data, []byte(placeholder), []byte(origin))
		}
		file, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = file.Write(data)
		return err
	})
	if err != nil {
		return nil, err
	}
	if err = zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func RegisterWeb(mux *http.ServeMux, web, plugin fs.FS, release bookmark.Release, host string) error {
	origin, err := siteOrigin(host)
	if err != nil {
		return err
	}
	archive, err := pluginZIP(plugin, origin)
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
