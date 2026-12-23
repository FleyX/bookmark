package domain

import (
	"strings"

	"github.com/FleyX/bookmark/internal/apperr"
)

type Feedback struct {
	UserID        int64
	Kind, Content string
}

func New(id int64, kind, content string) (Feedback, error) {
	if content == "" {
		return Feedback{}, apperr.Invalid("内容不能为空")
	}
	return Feedback{id, strings.ToLower(kind), content}, nil
}
