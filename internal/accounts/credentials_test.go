package accounts

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/FleyX/bookmark/internal/apperr"
)

// A disposable Java 1.6.0 account registered via PUT /user.
const javaSample = "3d76f26cb32c81acc7893c90811f58b7f67b6510"

func TestCredentials(t *testing.T) {
	if !matches(javaSample, "Sample_123") || matches(javaSample, "wrong") || matches("", "") || matches("", "password") {
		t.Fatal("legacy password handling")
	}
	a, b := passwordKey("pass123", randomID()), passwordKey("pass123", randomID())
	if a == b || !matches(a, "pass123") || matches(a, "bad") {
		t.Fatal("new password handling")
	}
}

func TestJWT(t *testing.T) {
	s := Service{Secret: []byte("test-server")}
	now := time.Now()
	token := s.token(1, now, expiry(true))
	if !s.signed(token) || s.signed(token+"x") || s.signed("bad") || s.signed("x"+token) || token == s.token(1, now, expiry(true)) {
		t.Fatal("token integrity/uniqueness")
	}
	s.Secret = []byte("different")
	if s.signed(token) {
		t.Fatal("incorrect signing key accepted")
	}
}

type failTransport struct{}

func (failTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("secret must not be leaked")
}

func TestSafeFailures(t *testing.T) {
	ctx := context.Background()
	s := Service{GitHub: GitHub{ClientID: "id", Secret: "secret", Transport: failTransport{}}, Mail: func(context.Context, string, string, string) error { return errors.New("secret must not be leaked") }}
	for _, err := range []error{s.send(ctx, "foo@test.invalid", "subject", "body"), s.Initialize(ctx, ""), s.ChangePassword(ctx, 1, "", "noDigits"), s.ResetPassword(ctx, "", "x", "")} {
		if err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatal("expected sanitized error")
		}
	}
	if _, err := s.OAuth(ctx, "github", "code", true); err == nil || err.Error() != "GitHub 授权请求失败，请稍后重试" {
		t.Fatal("unexpected exchange failure")
	}
}

func TestRegistrationValidation(t *testing.T) {
	s := Service{}
	for _, tc := range []struct{ name, email, password, message string }{
		{"", "a@test.invalid", "abc123", "用户名不能为空"},
		{"a!", "a@test.invalid", "abc123", "用户名为1-20位数字、字母或下划线"},
		{"test", "a@test.invalid", "", "密码不能为空"},
		{"test", "a@test.invalid", "a123", "密码为6-18位组合"},
		{"test", "", "abc123", "邮箱不能为空"},
		{"test", "not-an-address", "abc123", "请输入正确的邮箱"},
		{"test", strings.Repeat("a", 35) + "@test.invalid", "abc123", "邮箱最长40位"},
	} {
		_, err := s.Register(t.Context(), tc.name, tc.email, tc.password)
		if kind, message := apperr.Classify(err); kind != apperr.Parameter || message != tc.message {
			t.Errorf("got %v, want %s", err, tc.message)
		}
	}
}
