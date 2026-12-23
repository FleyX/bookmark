package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/FleyX/bookmark"
	"github.com/FleyX/bookmark/internal/accounts/handler"
	accounts "github.com/FleyX/bookmark/internal/accounts/service"
	"github.com/FleyX/bookmark/internal/api"
)

func TestContract(t *testing.T) {
	version, err := bookmark.ReleaseVersion()
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(api.API{
		PluginVersion: version.PluginVersion,
		Accounts:      handler.Handler{Service: accounts.New(nil, accounts.Transactions{}, accounts.Config{})},
		GlobalConfig: func(context.Context) (map[string]string, error) {
			return map[string]string{"pluginVersion": "0.1"}, nil
		},
		Authenticate: func(_ context.Context, token string) (*api.User, error) {
			if token == "ordinary" {
				return &api.User{ID: 2}, nil
			}
			return nil, nil
		},
	})
	defer server.Close()
	checkContract(t, server.URL, "ordinary", version.PluginVersion)
}

// Run the same cases against an isolated Java or Go site. A token must
// belong to an ordinary user on that specific site.
func TestLiveContract(t *testing.T) {
	origin := os.Getenv("BOOKMARK_TEST_ORIGIN")
	if origin == "" {
		t.Skip("需要 BOOKMARK_TEST_ORIGIN")
	}
	version, err := bookmark.ReleaseVersion()
	if err != nil {
		t.Fatal(err)
	}
	checkContract(t, origin, os.Getenv("BOOKMARK_TEST_TOKEN"), version.PluginVersion)
}

func checkContract(t *testing.T, origin, token, pluginVersion string) {
	const unauthenticated = `{"code":-1,"message":"您尚未登录","data":null}`
	client := &http.Client{
		Timeout:       5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	cases := []struct {
		name, method, path, body, token, want string
	}{
		{"global", "GET", "/common/config/global", "", "", fmt.Sprintf(`{"code":1,"message":null,"data":{"proxyExist":false,"bingImgSrc":"/files/public/bing.jpg","map":{"pluginVersion":%q,"githubClientId":""}}}`, pluginVersion)},
		{"wrong method", "POST", "/common/config/global", "", "", unauthenticated},
		{"private tree", "GET", "/bookmark/currentUser/snapshot", "", "", unauthenticated},
		{"private version", "GET", "/user/version", "", "", unauthenticated},
		{"private add", "PUT", "/bookmark", "{}", "", unauthenticated},
		{"private sync apply", "POST", "/bookmark/sync/apply", "{}", "", unauthenticated},
		{"private move", "POST", "/bookmark/moveNode", "{}", "invalid", unauthenticated},
		{"missing token", "GET", "/user/loginStatus", "", "", unauthenticated},
		{"invalid token", "GET", "/user/manage/page", "", "invalid", unauthenticated},
		{"business failure", "POST", "/user/oAuthLogin", `{"type":"unknown"}`, "", `{"code":0,"message":"不支持的登陆方式unknown","data":null}`},
		{"malformed JSON", "POST", "/user/resetPassword", "{", "", `{"code":0,"message":"服务器异常","data":null}`},
		{"password validation", "POST", "/user/resetPassword", `{"password":"short","email":"contract@example.invalid"}`, "", `{"code":-2,"message":"密码为6-18位数字、字母或下划线","data":null}`},
		{"login status", "GET", "/user/loginStatus", "", "$user", `{"code":1,"message":null,"data":null}`},
		{"admin only", "GET", "/user/manage/page", "", "$user", `{"code":-3,"message":"无权限访问","data":null}`},
		{"preflight", "OPTIONS", "/user/loginStatus", "", "", ""},
		{"head", "HEAD", "/common/config/global", "", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.token == "$user" {
				if token == "" {
					t.Skip("需要隔离普通账号的 BOOKMARK_TEST_TOKEN")
				}
				c.token = token
			}
			req, err := http.NewRequest(c.method, origin+"/bookmark/api"+c.path, strings.NewReader(c.body))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")
			if c.token != "" {
				req.Header.Set("jwt-token", c.token)
			}
			resp, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			b, err := io.ReadAll(resp.Body)
			if err != nil || resp.StatusCode != 200 || resp.Header.Get("Access-Control-Allow-Headers") != "Content-Type,jwt-token" {
				t.Fatalf("HTTP %d, headers %v, error %v", resp.StatusCode, resp.Header, err)
			}
			if c.want == "" {
				if len(b) != 0 {
					t.Errorf("unexpected body %s", b)
				}
				return
			}
			var got, want any
			if !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") || json.Unmarshal(b, &got) != nil || json.Unmarshal([]byte(c.want), &want) != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("got %s, want %s", b, c.want)
			}
		})
	}
}

func TestConfigFailure(t *testing.T) {
	var diagnostics bytes.Buffer
	handler := api.API{Log: log.New(&diagnostics, "", 0), GlobalConfig: func(context.Context) (map[string]string, error) {
		return nil, errors.New("database connection details")
	}}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest("GET", "/bookmark/api/common/config/global", nil))
	if !strings.Contains(diagnostics.String(), "database connection details") {
		t.Fatal("missing server diagnostics")
	}
	if strings.TrimSpace(w.Body.String()) != `{"code":0,"message":"服务器异常","data":null}` {
		t.Fatal(w.Body.String())
	}
}
