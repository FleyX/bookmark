package domain

import (
	"testing"

	"github.com/FleyX/bookmark/internal/apperr"
)

func TestFeedback(t *testing.T) {
	_, err := New(1, "bug", "")
	if kind, message := apperr.Classify(err); kind != apperr.Parameter || message != "内容不能为空" {
		t.Fatalf("unexpected validation error: %v", err)
	}
	entry, err := New(42, "AdViCe", "  ")
	if err != nil || entry != (Feedback{UserID: 42, Kind: "advice", Content: "  "}) {
		t.Fatalf("unexpected feedback: %+v, %v", entry, err)
	}
}
