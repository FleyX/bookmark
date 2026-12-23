package handler

import (
	_ "embed"
	"net/http"
)

//go:embed default-website-icon.svg
var globe []byte

func ServeDefault(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Write(globe)
}
