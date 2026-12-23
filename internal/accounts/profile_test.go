package accounts

import (
	"strings"
	"testing"

	"github.com/FleyX/bookmark/internal/apperr"
)

func TestEngineTemplate(t *testing.T) {
	for _, tc := range []struct {
		url   string
		valid bool
	}{
		{"https://example.invalid/search?q=%s", true},
		{"HTTP://localhost:8080/%s", true},
		{"http://[::1]/?q=%s", true},
		{"https://example.invalid/路径/%s", true},
		{"file:///tmp/%s", false},
		{"https://example.invalid/?q=%s %s", false},
		{"https://example.invalid/?q=%s&arg=%GG", false},
		{"https://example.invalid/", false},
		{"https://bad_host/%s", false},
	} {
		e := Engine{Name: "搜索", Icon: "icon-qita", URL: tc.url}
		if (e.validate() == nil) != tc.valid {
			t.Errorf("unexpected template validation: %s", tc.url)
		}
	}
	e := Engine{Name: strings.Repeat("😀", 10), Icon: "icon-qita", URL: "https://example.invalid/%s"}
	if err := e.validate(); err != nil {
		t.Fatal(err)
	}
	e.Name += "x"
	if e.validate() == nil {
		t.Fatal("Java length is measured in UTF-16 code units")
	}
}

func TestRejectedProfileInput(t *testing.T) {
	s := new(Service)
	for _, tc := range []struct {
		err     error
		message string
	}{
		{s.Rename(t.Context(), 1, "invalid_id"), "用户名为1-10位的数字或字母组合"},
		{s.Rename(t.Context(), 1, "12345678901"), "用户名为1-10位的数字或字母组合"},
		{s.Feedback(t.Context(), 1, "bug", ""), "内容不能为空"},
	} {
		if kind, message := apperr.Classify(tc.err); kind != apperr.Parameter || message != tc.message {
			t.Errorf("unexpected validation error: %v", tc.err)
		}
	}
}
