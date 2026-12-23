package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

func (a API) problemRequest(w http.ResponseWriter, r *http.Request, resource string, id int64) (any, error) {
	var body map[string]any
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 10<<20))
	decoder.UseNumber()
	if decoder.Decode(&body) != nil || decoder.Decode(new(any)) != io.EOF {
		return nil, io.ErrUnexpectedEOF
	}
	value, ok := body["delete"]
	if !ok {
		return nil, io.ErrUnexpectedEOF
	}
	// 1.6.0 reads ObjectNode.get("delete").asBoolean(). A missing key
	// fails above, while null, fractional numbers and "1" only inspect.
	var remove bool
	switch v := value.(type) {
	case bool:
		remove = v
	case string:
		remove = strings.TrimSpace(v) == "true"
	case json.Number:
		n, err := v.Int64()
		remove = err == nil && n != 0
	}
	if resource == "POST /user/dealAllUserBookmark" {
		return a.Bookmarks.ProblemPaths(r.Context(), nil, remove)
	}
	paths, err := a.Bookmarks.ProblemPaths(r.Context(), &id, remove)
	if len(paths) == 0 {
		return []string{}, err
	}
	return paths[id], err
}
