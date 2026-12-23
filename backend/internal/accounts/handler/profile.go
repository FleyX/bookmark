package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
)

func (a Handler) profileRequest(w http.ResponseWriter, r *http.Request, resource string, id int64) (any, error) {
	ctx := r.Context()
	s := a.Service
	switch resource {
	case "GET /announce/user":
		status, err := strconv.ParseInt(r.URL.Query().Get("status"), 10, 32)
		if err != nil {
			return nil, err
		}
		list, err := s.Announcements(ctx, id, int32(status))
		return announcements(list), err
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
	return nil, s.Rename(ctx, id, body.Username)
}
