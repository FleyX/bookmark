package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/FleyX/bookmark/internal/bookmarks/service"
)

func (a API) bookmarkRequest(w http.ResponseWriter, r *http.Request, resource string, owner int64) (any, error) {
	s, ctx := a.Bookmarks, r.Context()
	switch resource {
	case "GET /user/version":
		return s.Version(ctx, owner)
	case "GET /bookmark/currentUser":
		tree, err := s.Tree(ctx, owner)
		return treeResponse(tree), err
	case "GET /bookmark/currentUser/snapshot":
		snap, err := s.Snapshot(ctx, owner)
		return bookmarkSnapshot{UserID: snap.UserID, Version: snap.Version, Tree: treeResponse(snap.Tree)}, err
	case "GET /bookmark/currentUser/path":
		var path *string
		if q := r.URL.Query(); q.Has("path") {
			value := q.Get("path")
			path = &value
		}
		nodes, err := s.List(ctx, owner, path)
		return nodeList(nodes), err
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 10<<20))
	read := func(body any) bool { return decoder.Decode(body) == nil && decoder.Decode(new(any)) == io.EOF }
	switch resource {
	case "POST /bookmark/moveNode":
		var m *bookmarkMove
		if !read(&m) || m == nil {
			return nil, io.ErrUnexpectedEOF
		}
		return nil, s.Move(ctx, owner, service.Move(*m))
	case "POST /bookmark/batchDelete":
		var d bookmarkDeletion
		if !read(&d) {
			return nil, io.ErrUnexpectedEOF
		}
		return nil, s.Delete(ctx, owner, service.Deletion(d))
	}
	in, err := decodeBookmarkInput(decoder)
	if err != nil {
		return nil, err
	}
	if resource == "PUT /bookmark" {
		n, err := s.Add(ctx, owner, in)
		return nodeResponse(n), err
	}
	var detail bool
	switch strings.ToLower(strings.TrimSpace(r.URL.Query().Get("detail"))) {
	case "true", "on", "yes", "1":
		detail = true
	case "", "false", "off", "no", "0":
	default:
		return nil, io.ErrUnexpectedEOF
	}
	updated, err := s.Update(ctx, owner, in)
	if detail {
		return bookmarkEdit(updated), err
	}
	return updated.Icon, err
}

// Java defaults an omitted URL to ""; explicit null preserves a concurrent edit.
func decodeBookmarkInput(decoder *json.Decoder) (service.Input, error) {
	in := &bookmarkInput{URL: new(string)}
	if decoder.Decode(&in) != nil || in == nil || decoder.Decode(new(any)) != io.EOF {
		return service.Input{}, io.ErrUnexpectedEOF
	}
	return service.Input(*in), nil
}
