package handler

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/FleyX/bookmark/internal/preferences/service"
)

type Handler struct{ Service *service.Service }

type engineResponse struct {
	ID      int64  `json:"id"`
	UserID  int64  `json:"userId"`
	Checked int    `json:"checked"`
	Name    string `json:"name"`
	URL     string `json:"url"`
	Icon    string `json:"icon"`
}

type request struct {
	ID                                   *int32
	Name, URL, Icon, DefaultSearchEngine string
	// Preserve type checks from the old profile decoder.
	Username, Type, Content string
}

func (h Handler) Handle(w http.ResponseWriter, r *http.Request, resource string, id int64) (any, error) {
	ctx := r.Context()
	s := h.Service
	if resource == "GET /searchEngine/list" {
		engines, err := s.List(ctx, id)
		if err != nil {
			return nil, err
		}
		list := make([]engineResponse, len(engines))
		for i, e := range engines {
			list[i] = engineResponse{e.ID, e.UserID, e.Checked, e.Name, e.URL, e.Icon}
		}
		return list, nil
	}
	var body *request
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 10<<20))
	if decoder.Decode(&body) != nil || body == nil || decoder.Decode(new(any)) != io.EOF {
		return nil, io.ErrUnexpectedEOF
	}
	engine := service.Engine{Name: body.Name, URL: body.URL, Icon: body.Icon}
	if body.ID != nil {
		engine.ID = int64(*body.ID)
	}
	switch resource {
	case "POST /baseInfo/updateSearchEngine":
		return nil, s.SelectEngine(ctx, id, 0, "icon-"+body.DefaultSearchEngine, false)
	case "POST /searchEngine/insert", "POST /searchEngine/edit":
		return nil, s.Save(ctx, id, engine, resource == "POST /searchEngine/insert")
	case "POST /searchEngine/delete":
		// Java unboxes a required primitive ID only for deletion.
		if body.ID == nil {
			return nil, io.ErrUnexpectedEOF
		}
		return nil, s.SelectEngine(ctx, id, engine.ID, "", true)
	case "POST /searchEngine/setChecked":
		return nil, s.SelectEngine(ctx, id, engine.ID, "", false)
	default:
		return nil, io.ErrUnexpectedEOF
	}
}
