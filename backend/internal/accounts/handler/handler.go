package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"os"

	"github.com/FleyX/bookmark/internal/accounts/service"
)

// Handler receives the authenticated identity from the API permission check.
type Handler struct {
	*service.Service
	Files          *os.Root
	GitHubClientID string
	ProxyEnabled   bool
}

func (h Handler) GitHubConfig() (string, bool) { return h.GitHubClientID, h.ProxyEnabled }

func (a Handler) Handle(w http.ResponseWriter, r *http.Request, resource string, user *service.User, token string) (any, error) {
	ctx := r.Context()
	s := a.Service
	var body *struct {
		Username, Email, Str, AuthCode, Code string
		Password, Type                       *string
		OldPassword                          *string
		RememberMe                           bool
	}
	switch resource {
	case "PUT /user", "POST /user/login", "POST /user/oAuthLogin", "POST /user/resetPassword",
		"POST /user/checkPassword", "POST /baseInfo/password", "POST /baseInfo/email":
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 10<<20))
		if decoder.Decode(&body) != nil || body == nil || decoder.Decode(new(any)) != io.EOF {
			return nil, io.ErrUnexpectedEOF
		}
	}
	var password string
	if body != nil && body.Password != nil {
		password = *body.Password
	}
	var data any
	var err error
	switch resource {
	case "PUT /user":
		data, err = s.Register(ctx, body.Username, body.Email, password)
	case "POST /user/login":
		data, err = s.Login(ctx, body.Str, password, body.RememberMe)
	case "POST /user/oAuthLogin":
		kind := "null"
		if body.Type != nil {
			kind = *body.Type
		}
		data, err = s.OAuth(ctx, kind, body.Code, body.RememberMe)
	case "GET /user/authCode":
		err = s.SendCode(ctx, r.URL.Query().Get("email"))
	case "POST /user/resetPassword":
		err = s.ResetPassword(ctx, body.Email, password, body.AuthCode)
	case "GET /baseInfo/verifyEmail":
		err = s.VerifyEmail(ctx, r.URL.Query().Get("secret"))
	case "POST /user/checkPassword":
		if body.Password == nil {
			return nil, io.ErrUnexpectedEOF
		}
		data, err = s.CheckPassword(ctx, user.ID, password)
	case "POST /baseInfo/password":
		var old string
		if body.OldPassword != nil {
			old = *body.OldPassword
		}
		err = s.ChangePassword(ctx, user.ID, old, password)
	case "POST /baseInfo/email":
		err = s.UpdateEmail(ctx, user.ID, body.OldPassword, body.Email)
	case "GET /user/currentUserInfo":
		p, err := s.Profile(ctx, user.ID)
		return profile(p), err
	case "POST /user/logout":
		err = s.Logout(ctx, token)
	case "POST /user/pluginSession":
		data, err = s.PluginSession(ctx, user.ID, token)
	case "GET /user/manage/page", "GET /user/manage/detail", "PUT /user/manage", "POST /user/manage",
		"POST /user/manage/status", "POST /user/manage/admin", "POST /user/manage/resetPassword", "DELETE /user/manage":
		return a.manageRequest(w, r, resource)
	case "POST /baseInfo/username", "POST /user/icon", "GET /announce/user", "POST /announce/user/read":
		return a.profileRequest(w, r, resource, user.ID)
	default:
		return nil, http.ErrNotSupported
	}
	return data, err
}
