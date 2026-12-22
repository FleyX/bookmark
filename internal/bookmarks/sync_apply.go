package bookmarks

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// This is the V33 lastOperationResult shape. State returns the snapshot even
// when a later web edit has made the live tree different from this receipt.
type acceptedOperation struct {
	OperationID string      `json:"operationId"`
	Revision    string      `json:"revision"`
	Tree        []*SyncNode `json:"tree"`
	AcceptedAt  int64       `json:"acceptedAt,string"`
}

func (s *syncSession) accepted() (*acceptedOperation, error) {
	if s.in.OperationID == "" || s.in.OperationID != s.pair.LastID {
		return nil, nil
	}
	var r acceptedOperation
	if json.Unmarshal(s.pair.Receipt, &r) != nil || r.OperationID != s.in.OperationID || r.Tree == nil || r.Revision == "" {
		return nil, Error("同步操作记录异常，请联系管理员")
	}
	return &r, nil
}

func (r *acceptedOperation) response(replayed bool) any {
	return map[string]any{"operationId": r.OperationID, "revision": r.Revision, "tree": r.Tree, "replayed": replayed}
}

// The plugin reconciles its two baselines. The owner lock spans comparison,
// writes and acceptance, so an intervening change forces a fresh reconciliation.
func (s *syncSession) apply() (any, error) {
	if revision(s.tree, true) != s.in.Revision {
		return nil, Error("应用书签已在其他位置更新，请重新同步")
	}
	tree, err := s.resolveTree()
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
	r := acceptedOperation{s.in.OperationID, revision(tree, true), tree, time.Now().UnixMilli()}
	return r.response(false), s.saveOperation(r.OperationID, r.AcceptedAt, r)
}

// V33 can retain a Chrome association after a web move out of scope.
// The projection hides it. Do not treat that Chrome ID as a new bookmark.
// A successful apply omitting the stale association prunes it in saveMappings.
func (s *syncSession) checkLegacyMappings(ids []string) error {
	var outside int64
	err := s.tx.QueryRow(s.ctx, `SELECT COALESCE(min(i.app_bookmark_id),0) FROM bookmark_sync_item i
 JOIN bookmark b ON b.user_id=i.user_id AND b.bookmark_id=i.app_bookmark_id
 WHERE i.user_id=$1 AND i.pair_id=$2 AND i.chrome_id=ANY($3)
 AND NOT starts_with(b.path||'.',$4||'.')`, s.owner, s.in.PairID, ids, s.rootPath).Scan(&outside)
	if outside != 0 {
		return Error("应用书签不在当前同步目录内：" + strconv.FormatInt(outside, 10))
	}
	return err
}

type applyPlan struct {
	current  map[int64]*SyncNode
	byChrome map[string]*SyncNode
	desired  map[int64]*SyncNode
	parent   map[int64]*SyncNode
	claimed  map[string]*SyncNode
	count    int
}

func (s *syncSession) resolveTree() ([]*SyncNode, error) {
	root := &SyncNode{ChromeID: &s.in.ChromeRootID}
	p := applyPlan{
		current: s.current, byChrome: map[string]*SyncNode{},
		desired: map[int64]*SyncNode{}, parent: map[int64]*SyncNode{},
		claimed: map[string]*SyncNode{s.in.ChromeRootID: root},
	}
	for _, n := range s.current {
		if n.ChromeID != nil {
			p.byChrome[*n.ChromeID] = n
		}
	}
	tree, err := p.resolve(s.in.Tree, root, 0)
	if err != nil {
		return nil, err
	}
	if err = p.copies(s.in.CopyAssociations); err != nil {
		return nil, err
	}
	s.parents = make(map[string]string, len(p.claimed))
	for id := range p.claimed {
		s.parents[id] = ""
	}
	return tree, nil
}

func (p *applyPlan) resolve(nodes []*SubmittedNode, parent *SyncNode, depth int) ([]*SyncNode, error) {
	if depth > 100 {
		return nil, Error("书签目录层级过深，无法保存")
	}
	tree := make([]*SyncNode, 0, len(nodes))
	for _, in := range nodes {
		if in == nil {
			return nil, Error("同步书签节点不能为空")
		}
		p.count++
		if p.count > maxSyncNodes {
			return nil, Error("同步书签数量超过限制")
		}
		if utf8.RuneCountInString(*in.Title) > 2000 {
			return nil, Error("书签标题超过数据库长度限制：" + *in.Title)
		}
		if in.URL != nil {
			if len(*in.URL) > 65535 {
				return nil, Error("书签网址超过数据库长度限制：" + *in.Title)
			}
			if len(in.Children) > 0 {
				return nil, Error("书签节点不能包含子节点：" + *in.Title)
			}
		}
		n := &SyncNode{AppID: in.AppID, ChromeID: in.ChromeID, Title: *in.Title, URL: in.URL}
		if n.ChromeID != nil {
			cid := *n.ChromeID
			if strings.TrimSpace(cid) == "" {
				return nil, Error("Chrome 节点 id格式不正确")
			}
			if p.claimed[cid] != nil {
				return nil, Error("同步子树存在重复 Chrome 节点 id：" + cid)
			}
			p.claimed[cid] = n
			if mapped := p.byChrome[cid]; mapped != nil {
				if n.AppID != nil && *n.AppID != *mapped.AppID {
					return nil, Error("Chrome 节点已绑定到其他应用书签：" + cid)
				}
				n.AppID = mapped.AppID
			}
		}
		if n.AppID != nil {
			id := *n.AppID
			if p.desired[id] != nil {
				return nil, Error("同步子树存在重复应用书签 id：" + strconv.FormatInt(id, 10))
			}
			old := p.current[id]
			if old == nil {
				return nil, Error("应用书签不在当前同步目录内：" + strconv.FormatInt(id, 10))
			}
			if (old.URL == nil) != (in.URL == nil) {
				return nil, Error("书签类型与现有应用记录不一致：" + n.Title)
			}
			// Existing associations take priority over freshly copied Chrome IDs.
			if old.ChromeID != nil {
				n.ChromeID = old.ChromeID
				p.claimed[*n.ChromeID] = n
			}
			p.desired[id], p.parent[id] = n, parent
		}
		if n.URL == nil {
			children, err := p.resolve(in.Children, n, depth+1)
			if err != nil {
				return nil, err
			}
			n.Children = children
		}
		tree = append(tree, n)
	}
	return tree, nil
}

// Older plugins can submit IDs of locally created copies separately.
func (p *applyPlan) copies(copies []*CopyAssociation) error {
	seen := map[int64]bool{}
	for _, c := range copies {
		if c == nil {
			return Error("复制条目对应关系不完整")
		}
		id := *c.AppBookmarkID
		n := p.desired[id]
		if seen[id] || (p.claimed[c.ChromeID] != nil && p.claimed[c.ChromeID] != n) {
			return Error("复制条目对应关系存在重复项")
		}
		seen[id] = true
		if p.current[id] == nil {
			return Error("复制条目不在当前应用同步目录内")
		}
		if n == nil {
			return Error("复制条目不在本次同步子树内")
		}
		if n.ChromeID != nil && *n.ChromeID != c.ChromeID {
			return Error("复制条目对应关系与当前书签位置不一致，请重试")
		}
		if old := p.byChrome[c.ChromeID]; old != nil && *old.AppID != id {
			return Error("Chrome 节点已绑定到其他应用书签：" + c.ChromeID)
		}
		n.ChromeID = &c.ChromeID
		p.claimed[c.ChromeID] = n
	}
	for _, c := range copies {
		parent := p.parent[*c.AppBookmarkID]
		if parent.ChromeID == nil || *parent.ChromeID != c.ChromeParentID {
			return Error("复制条目不在当前 Chrome 同步目录位置")
		}
	}
	return nil
}
