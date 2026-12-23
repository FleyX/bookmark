package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
)

func (a API) bookmarkExtras(w http.ResponseWriter, r *http.Request, resource string, owner int64) (any, error) {
	s, ctx := a.Bookmarks, r.Context()
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
	switch resource {
	case "GET /bookmark/user/popular":
		nodes, err := s.Popular(ctx, owner)
		result := make([]bookmarkPopularItem, len(nodes))
		for i, n := range nodes {
			result[i].bookmarkNode = nodeResponse(n)
		}
		return result, err
	case "PUT /home/pin":
		var body *struct{ BookmarkID int32 }
		d := json.NewDecoder(r.Body)
		if d.Decode(&body) != nil || body == nil || d.Decode(new(any)) != io.EOF {
			return nil, io.ErrUnexpectedEOF
		}
		pin, err := s.Pin(ctx, owner, int64(body.BookmarkID))
		return bookmarkPin(pin), err
	case "POST /bookmark/uploadBookmarkFile":
		file, h, err := r.FormFile("file")
		if err != nil {
			return nil, err
		}
		defer file.Close()
		if !r.Form.Has("path") {
			return nil, io.ErrUnexpectedEOF
		}
		data, err := io.ReadAll(file)
		if err != nil {
			return nil, err
		}
		return nil, s.Import(ctx, owner, r.Form.Get("path"), h.Filename, data)
	}
	id, err := strconv.ParseInt(r.FormValue("id"), 10, 32)
	if err != nil {
		return nil, err
	}
	if resource == "DELETE /home/pin" {
		return nil, s.Unpin(ctx, owner, id)
	}
	return nil, s.Visit(ctx, owner, id)
}
