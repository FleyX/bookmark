package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/FleyX/bookmark/internal/accounts/domain"
	"github.com/FleyX/bookmark/internal/apperr"
)

func TestJWT(t *testing.T) {
	s := New(nil, Transactions{}, Config{Secret: []byte("test-server")})
	now := time.Now()
	token := s.token(1, now, expiry(true))
	if !s.signed(token) || s.signed(token+"x") || s.signed("bad") || s.signed("x"+token) || token == s.token(1, now, expiry(true)) {
		t.Fatal("token integrity/uniqueness")
	}
	s.config.Secret = []byte("different")
	if s.signed(token) {
		t.Fatal("incorrect signing key accepted")
	}
}

func TestSafeFailures(t *testing.T) {
	ctx := context.Background()
	s := New(nil, Transactions{}, Config{GitHub: func(context.Context, string) (Identity, error) {
		return Identity{}, apperr.Rule("GitHub 授权请求失败，请稍后重试")
	}, Mail: func(context.Context, string, string, string) error { return errors.New("secret must not be leaked") }})
	for _, err := range []error{s.send(ctx, "foo@test.invalid", "subject", "body"), s.Initialize(ctx, ""), s.ChangePassword(ctx, 1, "", "noDigits"), s.ResetPassword(ctx, "", "x", "")} {
		if err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatal("expected sanitized error")
		}
	}
	if _, err := s.OAuth(ctx, "github", "code", true); err == nil || err.Error() != "GitHub 授权请求失败，请稍后重试" {
		t.Fatal("unexpected exchange failure")
	}
}

func TestRandomSalt(t *testing.T) {
	a, b := passwordHash("pass123"), passwordHash("pass123")
	if a == b || !domain.Matches(a, "pass123") || !domain.Matches(b, "pass123") {
		t.Fatal("new password handling")
	}
}

func TestRegistrationValidation(t *testing.T) {
	s := New(nil, Transactions{}, Config{})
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
