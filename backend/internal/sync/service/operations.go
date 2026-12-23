package service

import (
	"encoding/json"
	"time"

	"github.com/FleyX/bookmark/internal/apperr"
	"github.com/FleyX/bookmark/internal/sync/domain"
)

type State struct {
	PairID, Revision, AppRevision string
	Tree                          []*domain.SyncNode
	Accepted                      *domain.AcceptedOperation
}
type Operation struct {
	OperationID, Revision string
	Tree                  []*domain.SyncNode
	Replayed              bool
}
type MergeResult struct {
	PairID string
	Tree   []*domain.SyncNode
}

func operation(r *domain.AcceptedOperation, replayed bool) Operation {
	return Operation{r.OperationID, r.Revision, r.Tree, replayed}
}

func (s *session) accepted() (*domain.AcceptedOperation, error) {
	if s.In.OperationID == "" || s.In.OperationID != s.pair.LastID {
		return nil, nil
	}
	var r domain.AcceptedOperation
	if json.Unmarshal(s.pair.Receipt, &r) != nil || r.OperationID != s.In.OperationID || r.Tree == nil || r.Revision == "" {
		return nil, apperr.Rule("同步操作记录异常，请联系管理员")
	}
	return &r, nil
}

// The plugin reconciles its two baselines. The owner lock spans comparison,
// writes and acceptance, so an intervening change forces a fresh reconciliation.
func (s *session) apply() (any, error) {
	if domain.Revision(s.Tree, true) != s.In.Revision {
		return nil, apperr.Rule("应用书签已在其他位置更新，请重新同步")
	}
	tree, err := s.ResolveTree()
	if err != nil {
		return nil, err
	}
	if err = s.checkScope("apply"); err != nil {
		return nil, err
	}
	if err = s.replaceTree(tree); err != nil {
		return nil, err
	}
	if err = s.saveMappings(tree); err != nil {
		return nil, err
	}
	r := domain.AcceptedOperation{OperationID: s.In.OperationID, Revision: domain.Revision(tree, true), Tree: tree, AcceptedAt: time.Now().UnixMilli()}
	return operation(&r, false), s.saveOperation(r.OperationID, r.AcceptedAt, r)
}

func (s *session) receipt() *domain.OverwriteReceipt {
	if s.pair == nil || len(s.pair.Receipt) == 0 {
		return nil
	}
	var r domain.OverwriteReceipt
	if json.Unmarshal(s.pair.Receipt, &r) != nil || r.ConfirmationID == "" || r.Tree == nil || r.Revision == "" {
		return nil
	}
	return &r
}

func (s *session) saveOperation(id string, acceptedAt int64, result any) error {
	ok, err := s.store.SaveOperation(s.ctx, s.Owner, s.In.PairID, id, acceptedAt, result)
	if err == nil && !ok {
		return apperr.Rule("保存同步操作结果失败，请重试")
	}
	return err
}

// A lookup after an uncertain network failure must never execute a write.
func (s *session) lookupConfirmation() (*domain.Confirmation, error) {
	in := s.In
	r := s.receipt()
	if r != nil && r.ConfirmationID == in.OperationID && r.PairID == in.PairID && r.Direction == in.Direction && r.Fingerprint == in.Fingerprint && r.ChromeHash == domain.ChromeHash(in.ChromeTree) {
		return r.Accepted(true), nil
	}
	if in.ReceiptOnly {
		return &domain.Confirmation{Stale: true}, nil
	}
	if s.pair != nil && !(r != nil && r.Direction == domain.KeepApp && r.FinalizeID == nil && in.Direction == domain.KeepApp) {
		return nil, apperr.Rule("同步目录对已建立，请重新开始首次同步")
	}
	return nil, nil
}

func (s *session) confirm() (any, error) {
	in := s.In
	p := s.Preview()
	if r := s.receipt(); p.Fingerprint != in.Fingerprint || (r != nil && r.ConfirmationID == in.OperationID) {
		return &domain.Confirmation{Stale: true, Preview: p}, nil
	}
	if err := domain.CheckPlan(p.Tree, new(int), 0); err != nil {
		return nil, err
	}
	if err := s.register(); err != nil {
		return nil, err
	}
	rev := p.AppRevision
	if p.Direction == domain.KeepBrowser {
		if err := s.replaceTree(p.Tree); err != nil {
			return nil, err
		}
		rev = domain.Revision(p.Tree, true)
	}
	if err := s.saveMappings(p.Tree); err != nil {
		return nil, err
	}
	r := domain.OverwriteReceipt{
		ConfirmationID: in.OperationID, PairID: in.PairID, Direction: in.Direction,
		Fingerprint: in.Fingerprint, ChromeHash: domain.ChromeHash(in.ChromeTree), Revision: rev,
		DeletedCount: p.DeletedCount, Affected: p.Affected, Tree: p.Tree, AcceptedAt: time.Now().UnixMilli(),
	}
	return r.Accepted(false), s.saveOperation(in.OperationID, r.AcceptedAt, r)
}

func (s *session) finalize() (any, error) {
	in := s.In
	r := s.receipt()
	if r == nil || r.ConfirmationID != in.ConfirmationID {
		return nil, apperr.Rule("首次同步确认记录不存在或已失效")
	}
	if r.Direction != domain.KeepApp {
		return nil, apperr.Rule("当前首次同步不需要 Chrome 写入完成确认")
	}
	result := Operation{in.FinalizeOperationID, r.Revision, r.Tree, r.FinalizeID != nil}
	if r.FinalizeID != nil {
		if *r.FinalizeID == in.FinalizeOperationID {
			return result, nil
		}
		return nil, apperr.Rule("首次同步完成操作已变化，请重试")
	}
	if err := s.loadRoot(); err != nil {
		return nil, err
	}
	if err := s.loadTree(); err != nil {
		return nil, err
	}
	if domain.Revision(s.Tree, false) != r.Revision {
		return nil, apperr.Rule("应用书签在首次同步确认后发生变化，请重新预览并确认")
	}
	seen := map[string]bool{in.ChromeRootID: true}
	if err := s.BindFinal(r.Tree, in.Tree, seen, map[int64]bool{}); err != nil {
		return nil, err
	}
	// Newly created Chrome IDs were not known during preview. Recheck
	// the current profile, including pairs registered since confirmation.
	in.ReplacementPairID = nil
	in.ChromeRootParentID = nil
	s.Parents = make(map[string]string, len(seen))
	for id := range seen {
		s.Parents[id] = ""
	}
	if err := s.checkScope("overwrite/finalize"); err != nil {
		return nil, err
	}
	if err := s.saveMappings(r.Tree); err != nil {
		return nil, err
	}
	r.FinalizeID = &in.FinalizeOperationID
	r.AcceptedAt = time.Now().UnixMilli()
	return result, s.saveOperation(in.FinalizeOperationID, r.AcceptedAt, r)
}
