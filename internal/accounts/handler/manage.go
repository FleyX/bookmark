package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"github.com/FleyX/bookmark/internal/apperr"
)

func (a Handler) manageRequest(w http.ResponseWriter, r *http.Request, resource string) (any, error) {
	ctx, s := r.Context(), a.Service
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
		pageData, err := s.UserPage(ctx, int(page), int(size), query.Get("keyword"))
		return userPage(pageData), err
	case "GET /user/manage/detail", "DELETE /user/manage":
		id, err := strconv.ParseInt(query.Get("userId"), 10, 32)
		if err != nil {
			return nil, err
		}
		if resource == "GET /user/manage/detail" {
			u, err := s.UserDetail(ctx, id)
			return UserDetail{ManagedUser: ManagedUser(u.ManagedUser), Bookmarks: u.Bookmarks}, err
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
		return nil, apperr.Invalid("用户id不能为空")
	}
	id := int64(*body.UserID)
	switch resource {
	case "POST /user/manage":
		return nil, s.EditUser(ctx, id, body.Username, body.Email)
	case "POST /user/manage/admin":
		if body.IsAdmin == nil {
			return nil, apperr.Invalid("管理员身份不能为空")
		}
		return nil, s.SetAdmin(ctx, id, *body.IsAdmin)
	case "POST /user/manage/status":
		if body.Status == nil {
			return nil, apperr.Invalid("用户状态不能为空")
		}
		return nil, s.SetStatus(ctx, id, int(*body.Status))
	case "POST /user/manage/resetPassword":
		return nil, s.ResetUserPassword(ctx, id, body.Password)
	}
	return nil, io.ErrUnexpectedEOF
}
