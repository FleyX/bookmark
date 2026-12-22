package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/FleyX/bookmark/internal/accounts"
)

func (a API) manageRequest(w http.ResponseWriter, r *http.Request, resource string) (any, error) {
	ctx, s := r.Context(), a.Accounts
	query := r.URL.Query()
	switch resource {
	case "GET /user/manage/page":
		page, err := strconv.ParseInt(query.Get("pageNum"), 10, 32)
		if err != nil {
			return nil, err
		}
		size, err := strconv.ParseInt(query.Get("pageSize"), 10, 32)
		if err != nil {
			return nil, err
		}
		return s.UserPage(ctx, int(page), int(size), query.Get("keyword"))
	case "GET /user/manage/detail", "DELETE /user/manage":
		id, err := strconv.ParseInt(query.Get("userId"), 10, 32)
		if err != nil {
			return nil, err
		}
		if resource == "GET /user/manage/detail" {
			return s.UserDetail(ctx, id)
		}
		if err := s.DeleteUser(ctx, id); err != nil {
			return nil, err
		}
		if a.Files != nil {
			s.CleanupAvatars(ctx, a.Files)
		}
		return nil, nil
	}
	var body *struct {
		UserID, Status            *int32
		Username, Email, Password string
		IsAdmin                   *bool
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 10<<20))
	if decoder.Decode(&body) != nil || body == nil || decoder.Decode(new(any)) != io.EOF {
		return nil, io.ErrUnexpectedEOF
	}
	if resource == "PUT /user/manage" {
		return nil, s.CreateUser(ctx, body.Username, body.Email, body.Password)
	}
	if body.UserID == nil {
		return nil, &accounts.Error{Code: -2, Message: "用户id不能为空"}
	}
	id := int64(*body.UserID)
	switch resource {
	case "POST /user/manage":
		return nil, s.EditUser(ctx, id, body.Username, body.Email)
	case "POST /user/manage/admin":
		if body.IsAdmin == nil {
			return nil, &accounts.Error{Code: -2, Message: "管理员身份不能为空"}
		}
		return nil, s.SetAdmin(ctx, id, *body.IsAdmin)
	case "POST /user/manage/status":
		if body.Status == nil {
			return nil, &accounts.Error{Code: -2, Message: "用户状态不能为空"}
		}
		return nil, s.SetStatus(ctx, id, int(*body.Status))
	case "POST /user/manage/resetPassword":
		return nil, s.ResetUserPassword(ctx, id, body.Password)
	}
	return nil, io.ErrUnexpectedEOF
}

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
