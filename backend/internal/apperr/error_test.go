package apperr

import (
	"errors"
	"fmt"
	"testing"
)

func TestClassify(t *testing.T) {
	for _, tc := range []struct {
		err     error
		kind    Kind
		message string
	}{
		{Invalid("参数错误"), Parameter, "参数错误"},
		{Rule("目录已变更"), Business, "目录已变更"},
		{Unauthenticated, Authentication, "您尚未登录"},
		{Forbidden, Permission, "无权限访问"},
		{errors.New("database details"), System, ""},
	} {
		got, msg := Classify(fmt.Errorf("private context: %w", tc.err))
		if got != tc.kind || msg != tc.message {
			t.Errorf("%v: got %v %q", tc.err, got, msg)
		}
	}
}
