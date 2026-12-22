// Package site manages the public upload directory and background updates.
package site

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const Background = "/files/public/bing.jpg"

func OpenFiles(dir string) (*os.Root, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	for _, name := range []string{"files", "public"} {
		if err := root.Mkdir(name, 0755); err != nil && !errors.Is(err, os.ErrExist) {
			root.Close()
			return nil, err
		}
		info, err := root.Lstat(name)
		if err != nil || !info.IsDir() {
			root.Close()
			return nil, errors.New("上传路径 files/public 必须为真实目录")
		}
		next, err := root.OpenRoot(name)
		root.Close()
		if err != nil {
			return nil, err
		}
		root = next
	}
	return root, nil
}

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

func RunBackground(ctx context.Context, root *os.Root, host string) {
	if host == "" {
		return
	}
	for {
		if err := refresh(ctx, root, strings.TrimRight(host, "/")); err != nil && ctx.Err() == nil {
			log.Print("获取必应每日一图失败，保留现有背景")
		}
		now := time.Now()
		midnight := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
		select {
		case <-ctx.Done():
			return
		case <-time.After(min(2*time.Hour, midnight.Sub(now))):
		}
	}
}

func refresh(ctx context.Context, root *os.Root, host string) error {
	client := http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	fetch := func(route string) (io.ReadCloser, error) {
		req, err := http.NewRequestWithContext(ctx, "GET", host+route, nil)
		if err != nil {
			return nil, err
		}
		res, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		if res.StatusCode != 200 {
			res.Body.Close()
			return nil, fmt.Errorf("HTTP %d", res.StatusCode)
		}
		return res.Body, nil
	}
	meta, err := fetch("/HPImageArchive.aspx?format=js&idx=0&n=1")
	if err != nil {
		return err
	}
	defer meta.Close()
	var doc struct{ Images []struct{ URL string } }
	if json.NewDecoder(io.LimitReader(meta, 1<<20)).Decode(&doc) != nil || len(doc.Images) == 0 || !strings.HasPrefix(doc.Images[0].URL, "/") {
		return errors.New("背景地址无效")
	}
	img, err := fetch(doc.Images[0].URL)
	if err != nil {
		return err
	}
	defer img.Close()
	tmp := fmt.Sprintf(".bing-%d", time.Now().UnixNano())
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	const limit = 16 << 20
	n, err := io.Copy(f, io.LimitReader(img, limit+1))
	closeErr := f.Close()
	if err != nil || closeErr != nil || n == 0 || n > limit {
		return errors.New("背景下载失败")
	}
	return root.Rename(tmp, "bing.jpg")
}
