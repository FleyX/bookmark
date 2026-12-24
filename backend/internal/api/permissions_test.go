package api

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	accounts "github.com/FleyX/bookmark/internal/accounts/service"
)

// TestAccounts replaces only session lookup. Dispatch still uses the real handler.
type TestAccounts struct {
	AccountHandler
	Token string
	User  accounts.User
}

func (a TestAccounts) Authenticate(_ context.Context, token string) (*accounts.User, error) {
	if token != a.Token {
		return nil, nil
	}
	return &a.User, nil
}

func TestPermissionBoundaries(t *testing.T) {
	handler := API{Accounts: TestAccounts{Token: "user", User: accounts.User{ID: 1}}}
	for _, resource := range []string{
		"GET /user/manage/page", "HEAD /user/manage/detail", "PUT /user/manage",
		"POST /user/manage", "POST /user/manage/status", "POST /user/manage/admin",
		"POST /user/manage/resetPassword", "DELETE /user/manage", "POST /user/updateAllUserIcon",
		"POST /user/dealAllUserBookmark", "POST /bookmark/allPinyinCreate",
	} {
		method, route, _ := strings.Cut(resource, " ")
		for token, want := range map[string]string{"invalid": "您尚未登录", "user": "无权限访问"} {
			r := httptest.NewRequest(method, prefix+route, nil)
			r.Header.Set("jwt-token", token)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != 200 || !strings.Contains(w.Body.String(), want) {
				t.Errorf("%s %s: %d %s", resource, token, w.Code, w.Body)
			}
		}
	}
	for _, resource := range []string{"POST /user/pluginSession", "POST /user/logout", "POST /baseInfo/email", "GET /user/currentUserInfo",
		"POST /user/checkPassword", "POST /baseInfo/password", "POST /baseInfo/username", "POST /user/icon",
		"GET /announce/user", "POST /announce/user/read", "GET /user/loginStatus", "GET /user/login", "POST /unknown"} {
		method, route, _ := strings.Cut(resource, " ")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(method, prefix+route, nil))
		if !strings.Contains(w.Body.String(), "您尚未登录") {
			t.Error(resource)
		}
	}
}

func TestPublicURLs(t *testing.T) {
	want := map[string]bool{
		"PUT /user": true, "POST /user/login": true, "GET /user/authCode": true,
		"POST /user/resetPassword": true, "POST /user/oAuthLogin": true,
		"GET /baseInfo/verifyEmail": true, "GET /common/config/global": true, "GET /home/pin": true,
	}
	for resource, access := range permissions {
		if access == public {
			if !want[resource] {
				t.Errorf("unexpected public URL %s", resource)
			}
			delete(want, resource)
		}
	}
	for resource := range want {
		t.Errorf("missing public URL %s", resource)
	}
}
