package service

import (
	"context"
	"errors"
	"testing"

	"github.com/FleyX/bookmark/internal/apperr"
)

type selection struct {
	Selection
	err error
}

func (selection) LockOwner(context.Context, int64) error { return nil }
func (s selection) FindForUpdate(context.Context, int64, int64, string) (Engine, bool, error) {
	return Engine{}, false, s.err
}

func TestSelectionErrors(t *testing.T) {
	failure := errors.New("lookup failed")
	for _, tc := range []struct {
		icon      string
		err, want error
	}{
		{"", nil, apperr.Rule("搜索引擎不存在或已删除")},
		{"icon-missing", nil, apperr.Rule("搜索引擎不存在")},
		{"icon-bing", failure, failure},
	} {
		s := New(nil, func(_ context.Context, work func(Selection) error) error { return work(selection{err: tc.err}) })
		if err := s.SelectEngine(t.Context(), 1, 2, tc.icon, false); !errors.Is(err, tc.want) {
			t.Errorf("got %v, want %v", err, tc.want)
		}
	}
}
