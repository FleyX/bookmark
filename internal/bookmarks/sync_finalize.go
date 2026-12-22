package bookmarks

import (
	"strconv"
	"strings"
	"time"
)

const inconsistentFinal Error = "首次同步完成结果与确认预览不一致"

func (s *syncSession) finalize() (any, error) {
	in := s.in
	r := s.receipt()
	if r == nil || r.ConfirmationID != in.ConfirmationID {
		return nil, Error("首次同步确认记录不存在或已失效")
	}
	if r.Direction != keepApp {
		return nil, Error("当前首次同步不需要 Chrome 写入完成确认")
	}
	result := map[string]any{"operationId": in.FinalizeOperationID, "revision": r.Revision, "tree": r.Tree, "replayed": r.FinalizeID != nil}
	if r.FinalizeID != nil {
		if *r.FinalizeID == in.FinalizeOperationID {
			return result, nil
		}
		return nil, Error("首次同步完成操作已变化，请重试")
	}
	if err := s.loadRoot(); err != nil {
		return nil, err
	}
	if err := s.loadTree(); err != nil {
		return nil, err
	}
	if revision(s.tree, false) != r.Revision {
		return nil, Error("应用书签在首次同步确认后发生变化，请重新预览并确认")
	}
	seen := map[string]bool{in.ChromeRootID: true}
	if err := s.bindFinal(r.Tree, in.Tree, seen, map[int64]bool{}); err != nil {
		return nil, err
	}
	// Newly created Chrome IDs were not known during preview. Recheck
	// the current profile, including pairs registered since confirmation.
	in.ReplacementPairID = nil
	in.ChromeRootParentID = nil
	s.parents = make(map[string]string, len(seen))
	for id := range seen {
		s.parents[id] = ""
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

// The browser may supply IDs for newly created copies only. Validate every
// position against the durable receipt before persisting any mapping.
func (s *syncSession) bindFinal(expected []*SyncNode, actual []*SubmittedNode, seen map[string]bool, apps map[int64]bool) error {
	if len(expected) != len(actual) {
		return inconsistentFinal
	}
	for i, n := range actual {
		e := expected[i]
		if n == nil {
			return Error("同步书签节点不能为空")
		}
		if n.ChromeID == nil || n.AppID == nil {
			return inconsistentFinal
		}
		cid, id := *n.ChromeID, *n.AppID
		if strings.TrimSpace(cid) == "" {
			return Error("Chrome 节点 id格式不正确")
		}
		if apps[id] {
			return Error("同步子树存在重复应用书签 id：" + strconv.FormatInt(id, 10))
		}
		if seen[cid] {
			return Error("同步子树存在重复 Chrome 节点 id：" + cid)
		}
		seen[cid], apps[id] = true, true
		if s.current[id] == nil {
			return Error("应用书签不在当前同步目录内：" + strconv.FormatInt(id, 10))
		}
		if (n.URL == nil) != (s.current[id].URL == nil) {
			return Error("书签类型与现有应用记录不一致：" + *n.Title)
		}
		if e.AppID == nil || *e.AppID != id || *n.Title != e.Title || (e.ChromeID != nil && *e.ChromeID != cid) ||
			(e.URL == nil) != (n.URL == nil) || (e.URL != nil && *e.URL != *n.URL) {
			return inconsistentFinal
		}
		e.ChromeID = n.ChromeID
		if err := s.bindFinal(e.Children, n.Children, seen, apps); err != nil {
			return err
		}
	}
	return nil
}
