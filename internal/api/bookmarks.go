package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/FleyX/bookmark/internal/bookmarks"
)

func (a API) bookmarkRequest(w http.ResponseWriter, r *http.Request, resource string, owner int64) (any, error) {
	s, ctx := a.Bookmarks, r.Context()
	switch resource {
	case "GET /user/version":
		return s.Version(ctx, owner)
	case "GET /bookmark/currentUser":
		return s.Tree(ctx, owner)
	case "GET /bookmark/currentUser/snapshot":
		return s.Snapshot(ctx, owner)
	case "GET /bookmark/currentUser/path":
		var path *string
		if q := r.URL.Query(); q.Has("path") {
			value := q.Get("path")
			path = &value
		}
		return s.List(ctx, owner, path)
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 10<<20))
	read := func(body any) bool { return decoder.Decode(body) == nil && decoder.Decode(new(any)) == io.EOF }
	switch resource {
	case "POST /bookmark/moveNode":
		var m *bookmarks.Move
		if !read(&m) || m == nil {
			return nil, io.ErrUnexpectedEOF
		}
		return nil, s.Move(ctx, owner, *m)
	case "POST /bookmark/batchDelete":
		var d bookmarks.Deletion
		if !read(&d) {
			return nil, io.ErrUnexpectedEOF
		}
		return nil, s.Delete(ctx, owner, d)
	}
	// Java defaults an omitted URL to ""; explicit null preserves a concurrent edit.
	in := &bookmarks.Input{URL: new(string)}
	if !read(&in) || in == nil {
		return nil, io.ErrUnexpectedEOF
	}
	if resource == "PUT /bookmark" {
		return s.Add(ctx, owner, *in)
	}
	var detail bool
	switch strings.ToLower(strings.TrimSpace(r.URL.Query().Get("detail"))) {
	case "true", "on", "yes", "1":
		detail = true
	case "", "false", "off", "no", "0":
	default:
		return nil, io.ErrUnexpectedEOF
	}
	updated, err := s.Update(ctx, owner, *in)
	if detail {
		return updated, err
	}
	return updated.Icon, err
}
