package api

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPermissionBoundaries(t *testing.T) {
	handler := API{Authenticate: func(_ context.Context, token string) (*User, error) {
		if token == "invalid" {
			return nil, nil
		}
		return &User{ID: 1, Admin: token == "admin"}, nil
	}}
	for _, resource := range []string{
		"GET /user/manage/page", "HEAD /user/manage/detail", "PUT /user/manage",
		"POST /user/manage", "POST /user/manage/status", "POST /user/manage/admin",
		"POST /user/manage/resetPassword", "DELETE /user/manage", "POST /user/updateAllUserIcon",
		"POST /user/dealAllUserBookmark", "POST /bookmark/allPinyinCreate",
	} {
		method, route, _ := strings.Cut(resource, " ")
		for token, want := range map[string]string{"invalid": "您尚未登录", "user": "无权限访问", "admin": ""} {
			r := httptest.NewRequest(method, prefix+route, nil)
			r.Header.Set("jwt-token", token)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if (want == "" && w.Code != 501) || !strings.Contains(w.Body.String(), want) {
				t.Errorf("%s %s: %d %s", resource, token, w.Code, w.Body)
			}
		}
	}
	for _, resource := range []string{"POST /user/pluginSession", "POST /user/logout", "POST /baseInfo/email", "GET /user/currentUserInfo", "GET /user/login", "POST /unknown"} {
		method, route, _ := strings.Cut(resource, " ")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(method, prefix+route, nil))
		if !strings.Contains(w.Body.String(), "您尚未登录") {
			t.Error(resource)
		}
	}
}
