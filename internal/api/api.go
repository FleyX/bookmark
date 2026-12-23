// Package api implements the /bookmark/api HTTP contract.
package api

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/FleyX/bookmark/internal/accounts"
	"github.com/FleyX/bookmark/internal/apperr"
	"github.com/FleyX/bookmark/internal/bookmarks"
	"github.com/FleyX/bookmark/internal/site"
)

const prefix = "/bookmark/api"

type User = accounts.User

type API struct {
	Preferences   func(http.ResponseWriter, *http.Request, string, int64) (any, error)
	Feedback      func(http.ResponseWriter, *http.Request, int64) (any, error)
	Log           *log.Logger
	Files         *os.Root
	Activity      *site.Activity
	PluginVersion string
	GlobalConfig  func(context.Context) (map[string]string, error)
	Accounts      *accounts.Service
	Bookmarks     *bookmarks.Service
	Authenticate  func(context.Context, string) (*User, error)
}

// Java's JacksonConfiguration uses JsonUtil.Include.ALWAYS, including for
// successful responses without data. Null and a missing key are distinct.
type Result struct {
	Code    int     `json:"code"`
	Message *string `json:"message"`
	Data    any     `json:"data"`
}

func Success(data any) Result { return Result{Code: 1, Data: data} }

func Failure(code int, message string) Result { return Result{Code: code, Message: &message} }

func write(w http.ResponseWriter, result Result) {
	if result.Code == -1 || result.Code == -3 {
		w.Header().Set("Content-Type", "application/json;charset=utf-8")
	} else {
		w.Header().Set("Content-Type", "application/json")
	}
	_ = json.NewEncoder(w).Encode(result)
}

func (a API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("Access-Control-Max-Age", "0")
	h.Set("Access-Control-Allow-Methods", "POST,GET,DELETE,OPTIONS,DELETE")
	h.Set("Access-Control-Allow-Headers", "Content-Type,jwt-token")
	method := r.Method
	if method == http.MethodOptions {
		return
	}
	if method == http.MethodHead {
		method = http.MethodGet
	}
	resource := method + " " + strings.TrimPrefix(r.URL.Path, prefix)
	var user *User
	token := r.Header.Get("jwt-token")
	authenticate := a.Authenticate
	if authenticate == nil && a.Accounts != nil {
		authenticate = a.Accounts.Authenticate
	}
	if token != "" && authenticate != nil {
		var err error
		user, err = authenticate(r.Context(), token)
		if err != nil {
			write(w, a.outcome(nil, err))
			return
		}
	}
	access := permissions[resource]
	if access != public && user == nil {
		write(w, a.outcome(nil, apperr.Unauthenticated))
		return
	}
	if access == admin && !user.Admin {
		write(w, a.outcome(nil, apperr.Forbidden))
		return
	}
	if access != public && a.Activity != nil {
		a.Activity.Record(user.ID)
	}
	switch resource {
	case "GET /user/manage/page", "GET /user/manage/detail", "PUT /user/manage", "POST /user/manage",
		"POST /user/manage/status", "POST /user/manage/admin", "POST /user/manage/resetPassword", "DELETE /user/manage":
		write(w, a.outcome(a.manageRequest(w, r, resource)))
	case "POST /bookmark/dealBadBookmark", "POST /user/dealAllUserBookmark":
		write(w, a.outcome(a.problemRequest(w, r, resource, user.ID)))
	case "POST /bookmark/allPinyinCreate":
		write(w, a.outcome(nil, a.Bookmarks.RebuildSearch(r.Context())))
	case "POST /baseInfo/updateSearchEngine",
		"GET /searchEngine/list", "POST /searchEngine/insert", "POST /searchEngine/edit", "POST /searchEngine/delete", "POST /searchEngine/setChecked":
		write(w, a.outcome(a.Preferences(w, r, resource, user.ID)))
	case "PUT /feedback":
		write(w, a.outcome(a.Feedback(w, r, user.ID)))
	case "POST /baseInfo/username", "POST /user/icon", "GET /announce/user", "POST /announce/user/read":
		write(w, a.outcome(a.profileRequest(w, r, resource, user.ID)))
	case "POST /bookmark/sync/merge", "POST /bookmark/sync/overwrite/preview", "POST /bookmark/sync/overwrite/confirm",
		"POST /bookmark/sync/overwrite/finalize", "GET /bookmark/sync/state", "POST /bookmark/sync/apply", "DELETE /bookmark/sync/unpair":
		write(w, a.syncRequest(w, r, user.ID))
	case "GET /user/version", "GET /bookmark/currentUser", "GET /bookmark/currentUser/snapshot", "GET /bookmark/currentUser/path",
		"PUT /bookmark", "POST /bookmark/updateOne", "POST /bookmark/moveNode", "POST /bookmark/batchDelete":
		write(w, a.outcome(a.bookmarkRequest(w, r, resource, user.ID)))
	case "POST /bookmark/updateCurrentUserIcon", "POST /user/updateAllUserIcon":
		write(w, a.outcome(nil, a.Bookmarks.RefreshIcons(r.Context(), user.ID, access == admin)))
	case "GET /common/config/global":
		write(w, a.config(r.Context()))
	case "GET /user/loginStatus":
		write(w, Success(nil))
	case "GET /home/pin":
		if user == nil {
			write(w, Success([]any{}))
			return
		}
		write(w, a.outcome(a.Bookmarks.Home(r.Context(), user.ID)))
	case "PUT /home/pin", "DELETE /home/pin", "POST /bookmark/visitNum", "GET /bookmark/user/popular", "POST /bookmark/uploadBookmarkFile":
		write(w, a.outcome(a.bookmarkExtras(w, r, resource, user.ID)))
	default:
		a.accountRequest(w, r, resource, user, token)
	}
}

// Unlisted routes require authentication. Keep method and path together.
type accessLevel int

const (
	public accessLevel = iota + 1
	admin
)

var permissions = map[string]accessLevel{
	"PUT /user": public, "POST /user/login": public, "GET /user/authCode": public,
	"POST /user/resetPassword": public, "POST /user/oAuthLogin": public,
	"GET /baseInfo/verifyEmail": public, "GET /common/config/global": public, "GET /home/pin": public,
	"GET /user/manage/page": admin, "GET /user/manage/detail": admin,
	"PUT /user/manage": admin, "POST /user/manage": admin, "POST /user/manage/status": admin,
	"POST /user/manage/admin": admin, "POST /user/manage/resetPassword": admin,
	"DELETE /user/manage": admin, "POST /user/updateAllUserIcon": admin,
	"POST /user/dealAllUserBookmark": admin, "POST /bookmark/allPinyinCreate": admin,
}

type globalConfig struct {
	ProxyExist bool              `json:"proxyExist"`
	BingImgSrc string            `json:"bingImgSrc"`
	Map        map[string]string `json:"map"`
}

func (a API) config(ctx context.Context) Result {
	values, err := a.GlobalConfig(ctx)
	if err != nil {
		return a.outcome(nil, err)
	}
	values["pluginVersion"] = a.PluginVersion
	config := globalConfig{BingImgSrc: site.Background, Map: values}
	values["githubClientId"] = ""
	if a.Accounts != nil {
		values["githubClientId"] = a.Accounts.GitHub.ClientID
		config.ProxyExist = a.Accounts.GitHub.ProxyEnabled
	}
	return Success(config)
}

func (a API) outcome(data any, err error) Result {
	if err == nil {
		return Success(data)
	}
	kind, message := apperr.Classify(err)
	switch kind {
	case apperr.Parameter:
		return Failure(-2, message)
	case apperr.Business:
		return Failure(0, message)
	case apperr.Authentication:
		return Failure(-1, message)
	case apperr.Permission:
		return Failure(-3, message)
	default:
		if a.Log != nil {
			a.Log.Printf("API 服务器异常: %v", err)
		}
		return Failure(0, "服务器异常")
	}
}

func (a API) accountRequest(w http.ResponseWriter, r *http.Request, resource string, user *User, token string) {
	ctx := r.Context()
	s := a.Accounts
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
			write(w, Failure(0, "服务器异常"))
			return
		}
	}
	var password string
	if body != nil && body.Password != nil {
		password = *body.Password
	}
	if s == nil {
		http.NotFound(w, r)
		return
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
			write(w, Failure(0, "服务器异常"))
			return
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
		data, err = s.Profile(ctx, user.ID)
	case "POST /user/logout":
		err = s.Logout(ctx, token)
	case "POST /user/pluginSession":
		data, err = s.PluginSession(ctx, user.ID, token)
	default:
		http.NotFound(w, r)
		return
	}
	write(w, a.outcome(data, err))
}
