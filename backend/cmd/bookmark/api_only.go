//go:build !integrated

package main

import (
	"net/http"

	"github.com/FleyX/bookmark"
)

// API development and manual migration builds need no frontend toolchain.
func registerWeb(*http.ServeMux, bookmark.Release) error { return nil }
