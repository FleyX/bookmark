package handler

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/FleyX/bookmark/internal/feedback/service"
)

type request struct {
	Type, Content string
	// The old profile decoder rejected invalid types even on unused fields.
	ID                                             *int32
	Name, URL, Icon, Username, DefaultSearchEngine string
}

// A successful submission has a null data field.
type response struct{}

type Handler struct{ Service *service.Service }

func (h Handler) Submit(w http.ResponseWriter, r *http.Request, id int64) (any, error) {
	var body *request
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 10<<20))
	if decoder.Decode(&body) != nil || body == nil || decoder.Decode(new(any)) != io.EOF {
		return nil, io.ErrUnexpectedEOF
	}
	return (*response)(nil), h.Service.Submit(r.Context(), id, body.Type, body.Content)
}
