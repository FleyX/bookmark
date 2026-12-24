//go:build integrated

package main

import (
	"embed"
	"io/fs"
	"net/http"
	"os"

	"github.com/FleyX/bookmark"
	"github.com/FleyX/bookmark/internal/site/handler"
)

// scripts/build/build-go-site.sh prepares both trees in a disposable module copy.
// Vite may emit chunks beginning with an underscore.
//
//go:embed all:web plugin
var assets embed.FS

func registerWeb(mux *http.ServeMux, release bookmark.Release) error {
	web, err := fs.Sub(assets, "web")
	if err != nil {
		return err
	}
	plugin, err := fs.Sub(assets, "plugin")
	if err != nil {
		return err
	}
	return handler.RegisterWeb(mux, web, plugin, release, os.Getenv("BOOKMARK_HOST"))
}
