package domain

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// V33 can retain a Chrome association after a web move out of scope.
// The projection hides it. Do not treat that Chrome ID as a new bookmark.
// A successful apply omitting the stale association prunes it in saveMappings.
func (s *Plan) CheckLegacyMappings() error {
	var outside int64
	for id, chrome := range s.Mappings {
		if _, claimed := s.Parents[chrome]; claimed && s.Current[id] == nil && (outside == 0 || id < outside) {
			outside = id
		}
	}
	if outside != 0 {
		return Error("应用书签不在当前同步目录内：" + strconv.FormatInt(outside, 10))
	}
	return nil
}

type applyPlan struct {
	current  map[int64]*SyncNode
	byChrome map[string]*SyncNode
	desired  map[int64]*SyncNode
	parent   map[int64]*SyncNode
	claimed  map[string]*SyncNode
	count    int
}

func (s *Plan) ResolveTree() ([]*SyncNode, error) {
	root := &SyncNode{ChromeID: &s.In.ChromeRootID}
	p := applyPlan{
		current: s.Current, byChrome: map[string]*SyncNode{},
		desired: map[int64]*SyncNode{}, parent: map[int64]*SyncNode{},
		claimed: map[string]*SyncNode{s.In.ChromeRootID: root},
	}
	for _, n := range s.Current {
		if n.ChromeID != nil {
			p.byChrome[*n.ChromeID] = n
		}
	}
	tree, err := p.resolve(s.In.Tree, root, 0)
	if err != nil {
		return nil, err
	}
	if err = p.copies(s.In.CopyAssociations); err != nil {
		return nil, err
	}
	s.Parents = make(map[string]string, len(p.claimed))
	for id := range p.claimed {
		s.Parents[id] = ""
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

const inconsistentFinal Error = "首次同步完成结果与确认预览不一致"

// The browser may supply IDs for newly created copies only. Validate every
// position against the durable receipt before persisting any mapping.
func (s *Plan) BindFinal(expected []*SyncNode, actual []*SubmittedNode, seen map[string]bool, apps map[int64]bool) error {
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
		if s.Current[id] == nil {
			return Error("应用书签不在当前同步目录内：" + strconv.FormatInt(id, 10))
		}
		if (n.URL == nil) != (s.Current[id].URL == nil) {
			return Error("书签类型与现有应用记录不一致：" + *n.Title)
		}
		if e.AppID == nil || *e.AppID != id || *n.Title != e.Title || (e.ChromeID != nil && *e.ChromeID != cid) ||
			(e.URL == nil) != (n.URL == nil) || (e.URL != nil && *e.URL != *n.URL) {
			return inconsistentFinal
		}
		e.ChromeID = n.ChromeID
		if err := s.BindFinal(e.Children, n.Children, seen, apps); err != nil {
			return err
		}
	}
	return nil
}
