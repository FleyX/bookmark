// Package api implements the /bookmark/api HTTP contract.
package api

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strings"

	accounts "github.com/FleyX/bookmark/internal/accounts/service"
	"github.com/FleyX/bookmark/internal/apperr"
	bookmarks "github.com/FleyX/bookmark/internal/bookmarks/service"
	"github.com/FleyX/bookmark/internal/site"
)

const prefix = "/bookmark/api"

type User = accounts.User

type AccountHandler interface {
	Authenticate(context.Context, string) (*User, error)
	GitHubConfig() (string, bool)
	Handle(http.ResponseWriter, *http.Request, string, *User, string) (any, error)
}

type API struct {
	Preferences   func(http.ResponseWriter, *http.Request, string, int64) (any, error)
	Feedback      func(http.ResponseWriter, *http.Request, int64) (any, error)
	Log           *log.Logger
	Activity      *site.Activity
	PluginVersion string
	GlobalConfig  site.ConfigReader
	Accounts      AccountHandler
	Bookmarks     *bookmarks.Service
	Sync          func(http.ResponseWriter, *http.Request, string, int64) (any, error)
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
	case "POST /bookmark/dealBadBookmark", "POST /user/dealAllUserBookmark":
		write(w, a.outcome(a.problemRequest(w, r, resource, user.ID)))
	case "POST /bookmark/allPinyinCreate":
		write(w, a.outcome(nil, a.Bookmarks.RebuildSearch(r.Context())))
	case "POST /baseInfo/updateSearchEngine",
		"GET /searchEngine/list", "POST /searchEngine/insert", "POST /searchEngine/edit", "POST /searchEngine/delete", "POST /searchEngine/setChecked":
		write(w, a.outcome(a.Preferences(w, r, resource, user.ID)))
	case "PUT /feedback":
		write(w, a.outcome(a.Feedback(w, r, user.ID)))
	case "POST /bookmark/sync/merge", "POST /bookmark/sync/overwrite/preview", "POST /bookmark/sync/overwrite/confirm",
		"POST /bookmark/sync/overwrite/finalize", "GET /bookmark/sync/state", "POST /bookmark/sync/apply", "DELETE /bookmark/sync/unpair":
		action := strings.TrimPrefix(r.URL.Path, prefix+"/bookmark/sync/")
		write(w, a.outcome(a.Sync(w, r, action, user.ID)))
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
		write(w, a.outcome(homeResponse(a.Bookmarks.Home(r.Context(), user.ID))))
	case "PUT /home/pin", "DELETE /home/pin", "POST /bookmark/visitNum", "GET /bookmark/user/popular", "POST /bookmark/uploadBookmarkFile":
		write(w, a.outcome(a.bookmarkExtras(w, r, resource, user.ID)))
	default:
		if a.Accounts == nil {
			http.NotFound(w, r)
			return
		}
		data, err := a.Accounts.Handle(w, r, resource, user, token)
		if err == http.ErrNotSupported {
			http.NotFound(w, r)
			return
		}
		write(w, a.outcome(data, err))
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
	config := globalConfig{BingImgSrc: site.Background}
	var clientID string
	if a.Accounts != nil {
		clientID, config.ProxyExist = a.Accounts.GitHubConfig()
	}
	values, err := a.GlobalConfig.PublicConfig(ctx, a.PluginVersion, clientID)
	if err != nil {
		return a.outcome(nil, err)
	}
	config.Map = values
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
