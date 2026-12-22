// Package api implements the /bookmark/api HTTP contract.
package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
)

const prefix = "/bookmark/api"

type User struct {
	ID    int64
	Admin bool
}

type API struct {
	PluginVersion string
	GlobalConfig  func(context.Context) (map[string]string, error)
	// Until a session provider is installed, every request is anonymous.
	Authenticate func(context.Context, string) (*User, error)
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
	resource := method + " " + r.URL.Path
	switch resource {
	case "GET " + prefix + "/common/config/global":
		write(w, a.config(r.Context()))
		return
	case "POST " + prefix + "/user/resetPassword":
		validateResetPassword(w, r)
		return
	}

	var user *User
	if token := r.Header.Get("jwt-token"); token != "" && a.Authenticate != nil {
		var err error
		user, err = a.Authenticate(r.Context(), token)
		if err != nil {
			write(w, Failure(0, "服务器异常"))
			return
		}
	}
	if user == nil {
		write(w, Failure(-1, "您尚未登录"))
		return
	}
	switch resource {
	case "GET " + prefix + "/user/loginStatus":
		write(w, Success(nil))
	case "GET " + prefix + "/user/manage/page":
		if !user.Admin {
			write(w, Failure(-3, "无权限访问"))
			return
		}
		w.WriteHeader(http.StatusNotImplemented)
	default:
		http.NotFound(w, r)
	}
}

type globalConfig struct {
	ProxyExist bool              `json:"proxyExist"`
	BingImgSrc string            `json:"bingImgSrc"`
	Map        map[string]string `json:"map"`
}

func (a API) config(ctx context.Context) Result {
	values, err := a.GlobalConfig(ctx)
	if err != nil {
		return Failure(0, "服务器异常")
	}
	values["pluginVersion"] = a.PluginVersion
	values["githubClientId"] = ""
	return Success(globalConfig{BingImgSrc: "/files/public/bing.jpg", Map: values})
}

var passwordPattern = regexp.MustCompile(`^\w{6,18}$`)

// Preserve the input boundary of UserServiceImpl.resetPassword. Account
// changes require the verification-code and session services.
func validateResetPassword(w http.ResponseWriter, r *http.Request) {
	var body *struct {
		Password string `json:"password"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 10<<20))
	if decoder.Decode(&body) != nil || body == nil || decoder.Decode(new(any)) != io.EOF {
		write(w, Failure(0, "服务器异常"))
		return
	}
	if !passwordPattern.MatchString(body.Password) {
		write(w, Failure(-2, "密码为6-18位数字、字母或下划线"))
		return
	}
	w.WriteHeader(http.StatusNotImplemented)
}
