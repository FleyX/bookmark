package service

import (
	"context"
	"errors"
	"testing"

	"github.com/FleyX/bookmark/internal/apperr"
	bookmarks "github.com/FleyX/bookmark/internal/bookmarks/service"
	"github.com/FleyX/bookmark/internal/sync/domain"
)

type failingWriter struct {
	treeWriter
	err error
}

func (w failingWriter) SaveNode(context.Context, *bookmarks.Node) error { return w.err }

type missingReceipt struct{ Store }

func (missingReceipt) SaveOperation(context.Context, int64, string, string, int64, any) (bool, error) {
	return false, nil
}

func TestApplyRejectsStaleTreeAndPropagatesWriteFailure(t *testing.T) {
	title := "目录"
	in := Input{Tree: []*SubmittedNode{{Title: &title}}}
	s := session{ctx: t.Context(), Plan: domain.Plan{In: &in, Tree: []*Node{}}}
	if _, err := s.apply(); err != apperr.Rule("应用书签已在其他位置更新，请重新同步") {
		t.Fatal(err)
	}
	in.Revision = domain.Revision(s.Tree, true)
	failure := errors.New("bookmark storage failure")
	s.writer = failingWriter{err: failure}
	s.store = emptyPeers{}
	if _, err := s.apply(); !errors.Is(err, failure) {
		t.Fatal(err)
	}
}

type emptyPeers struct{ Store }

func (emptyPeers) Peers(context.Context, int64, string) ([]domain.Pair, error) { return nil, nil }

func TestReceiptFailure(t *testing.T) {
	s := session{ctx: t.Context(), Plan: domain.Plan{In: &Input{OperationID: "operation"}}, store: missingReceipt{}}
	if err := s.saveOperation("operation", 1, nil); err != apperr.Rule("保存同步操作结果失败，请重试") {
		t.Fatal(err)
	}
	s.pair = &domain.Pair{LastID: "operation", Receipt: []byte("{}")}
	if _, err := s.accepted(); err != apperr.Rule("同步操作记录异常，请联系管理员") {
		t.Fatal(err)
	}
}
