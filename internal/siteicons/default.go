package siteicons

import (
	_ "embed"
	"net/http"
)

const Default = "/static/img/default-website-icon.svg"

//go:embed default-website-icon.svg
var globe []byte

func ServeDefault(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Write(globe)
}

func Display(kind int, icon string) string {
	if kind == 0 && icon == "" {
		return Default
	}
	return icon
}
