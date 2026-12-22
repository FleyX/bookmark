package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"github.com/FleyX/bookmark/internal/accounts"
)

func (a API) profileRequest(w http.ResponseWriter, r *http.Request, resource string, id int64) (any, error) {
	ctx := r.Context()
	s := a.Accounts
	switch resource {
	case "GET /searchEngine/list":
		return s.Engines(ctx, id)
	case "GET /announce/user":
		status, err := strconv.ParseInt(r.URL.Query().Get("status"), 10, 32)
		if err != nil {
			return nil, err
		}
		return s.Announcements(ctx, id, int32(status))
	case "POST /announce/user/read":
		r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
		value, err := strconv.ParseInt(r.FormValue("notifyAnnounceId"), 10, 32)
		if err != nil {
			return nil, err
		}
		return nil, s.ReadAnnouncement(ctx, id, value)
	case "POST /user/icon":
		r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
		file, header, err := r.FormFile("file")
		if err != nil {
			return nil, err
		}
		defer file.Close()
		return s.UpdateIcon(ctx, a.Files, id, header.Filename, file)
	}
	var body *struct {
		ID                                           *int32
		Name, URL, Icon                              string
		Username, DefaultSearchEngine, Type, Content string
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 10<<20))
	if decoder.Decode(&body) != nil || body == nil || decoder.Decode(new(any)) != io.EOF {
		return nil, io.ErrUnexpectedEOF
	}
	engine := accounts.Engine{Name: body.Name, URL: body.URL, Icon: body.Icon}
	if body.ID != nil {
		engine.ID = int64(*body.ID)
	}
	switch resource {
	case "POST /baseInfo/username":
		return nil, s.Rename(ctx, id, body.Username)
	case "PUT /feedback":
		return nil, s.Feedback(ctx, id, body.Type, body.Content)
	case "POST /baseInfo/updateSearchEngine":
		return nil, s.SelectEngine(ctx, id, 0, "icon-"+body.DefaultSearchEngine, false)
	case "POST /searchEngine/insert", "POST /searchEngine/edit":
		return nil, s.SaveEngine(ctx, id, engine, resource == "POST /searchEngine/insert")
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
