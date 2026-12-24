package service

import (
	"testing"

	"github.com/FleyX/bookmark/internal/apperr"
)

func TestRejectedProfileInput(t *testing.T) {
	s := New(nil, Transactions{}, Config{})
	for _, tc := range []struct {
		err     error
		message string
	}{
		{s.Rename(t.Context(), 1, "invalid_id"), "用户名为1-10位的数字或字母组合"},
		{s.Rename(t.Context(), 1, "12345678901"), "用户名为1-10位的数字或字母组合"},
	} {
		if kind, message := apperr.Classify(tc.err); kind != apperr.Parameter || message != tc.message {
			t.Errorf("unexpected validation error: %v", tc.err)
		}
	}
}
