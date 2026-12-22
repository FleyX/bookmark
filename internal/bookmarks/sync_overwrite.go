package bookmarks

import (
	"encoding/json"
	"net/url"
	"path"
	"strings"
	"time"
)

type preview struct {
	PairID       string            `json:"pairId"`
	Direction    string            `json:"direction"`
	Fingerprint  string            `json:"fingerprint"`
	AppRevision  string            `json:"appRevision"`
	DeletedCount int               `json:"deletedCount"`
	Affected     []affectedProfile `json:"affectedProfiles"`
	Tree         []*SyncNode       `json:"tree"`
}

type overwriteReceipt struct {
	ConfirmationID string            `json:"confirmationId"`
	FinalizeID     *string           `json:"finalizeOperationId"`
	PairID         string            `json:"pairId"`
	Direction      string            `json:"direction"`
	Fingerprint    string            `json:"fingerprint"`
	ChromeHash     string            `json:"chromeTreeHash"`
	Revision       string            `json:"revision"`
	DeletedCount   int               `json:"deletedCount"`
	Affected       []affectedProfile `json:"affectedProfiles"`
	Tree           []*SyncNode       `json:"tree"`
	AcceptedAt     int64             `json:"acceptedAt,string"`
}

type confirmation struct {
	Stale       bool        `json:"stale"`
	Replayed    bool        `json:"replayed"`
	Preview     *preview    `json:"preview"`
	PairID      *string     `json:"pairId"`
	OperationID *string     `json:"operationId"`
	Revision    *string     `json:"revision"`
	Tree        []*SyncNode `json:"tree"`
}

func (r *overwriteReceipt) accepted(replay bool) *confirmation {
	return &confirmation{Replayed: replay, PairID: &r.PairID, OperationID: &r.ConfirmationID, Revision: &r.Revision, Tree: r.Tree}
}

func (s *syncSession) receipt() *overwriteReceipt {
	if s.pair == nil || len(s.pair.Receipt) == 0 {
		return nil
	}
	var r overwriteReceipt
	if json.Unmarshal(s.pair.Receipt, &r) != nil || r.ConfirmationID == "" || r.Tree == nil || r.Revision == "" {
		return nil
	}
	return &r
}

func (s *syncSession) saveOperation(id string, acceptedAt int64, result any) error {
	tag, err := s.tx.Exec(s.ctx, `UPDATE bookmark_sync_pair SET last_operation_id=$3,last_operation_accepted_at=$4,
 last_operation_result=$5,update_time=$4 WHERE user_id=$1 AND pair_id=$2`, s.owner, s.in.PairID, id, acceptedAt, result)
	if err == nil && tag.RowsAffected() != 1 {
		return Error("保存同步操作结果失败，请重试")
	}
	return err
}

// A lookup after an uncertain network failure must never execute a write.
func (s *syncSession) lookupConfirmation() (*confirmation, error) {
	in := s.in
	r := s.receipt()
	if r != nil && r.ConfirmationID == in.OperationID && r.PairID == in.PairID && r.Direction == in.Direction && r.Fingerprint == in.Fingerprint && r.ChromeHash == chromeHash(in.ChromeTree) {
		return r.accepted(true), nil
	}
	if in.ReceiptOnly {
		return &confirmation{Stale: true}, nil
	}
	if s.pair != nil && !(r != nil && r.Direction == keepApp && r.FinalizeID == nil && in.Direction == keepApp) {
		return nil, Error("同步目录对已建立，请重新开始首次同步")
	}
	return nil, nil
}

// Only overwrites canonicalize URLs. Keep raw escapes, query and fragment.
func canonicalURL(value string) string {
	u, err := url.Parse(value)
	if err != nil || u.Scheme == "" || u.Hostname() == "" || strings.ContainsAny(value, " <>\\\"{}|^\u0060") {
		return value
	}
	start := strings.Index(value, "://") + 3
	if start < 3 {
		return value
	}
	rest := value[start:]
	end := strings.IndexAny(rest, "/?#")
	if end < 0 {
		end = len(rest)
	}
	authority := rest[:end]
	user := authority[:strings.LastIndexByte(authority, '@')+1]
	raw, suffix := rest[end:], ""
	if i := strings.IndexAny(raw, "?#"); i >= 0 {
		raw, suffix = raw[:i], raw[i:]
	}
	clean := "/"
	if raw != "" {
		clean = path.Clean(raw)
		if clean != "/" && (strings.HasSuffix(raw, "/") || strings.HasSuffix(raw, "/.") || strings.HasSuffix(raw, "/..")) {
			clean += "/"
		}
	}
	return strings.ToLower(u.Scheme) + "://" + user + strings.ToLower(u.Host) + clean + suffix
}

func chromeProjection(tree []*ChromeNode) []*SyncNode {
	result := make([]*SyncNode, 0, len(tree))
	for _, c := range tree {
		n := &SyncNode{ChromeID: &c.ID, Title: *c.Title, URL: c.URL}
		if c.URL == nil {
			n.Children = chromeProjection(c.Children)
		}
		result = append(result, n)
	}
	return result
}

func (s *syncSession) preview() *preview {
	appRevision := revision(s.tree, false)
	p := &preview{PairID: s.in.PairID, Direction: s.in.Direction, Fingerprint: s.fingerprint(appRevision), AppRevision: appRevision, Affected: s.affected}
	chrome := chromeProjection(s.in.ChromeTree)
	if p.Direction == keepApp {
		p.DeletedCount = len(s.parents) - 1
		p.Tree = p.match(s.tree, chrome)
	} else {
		p.DeletedCount = len(s.current)
		p.Tree = p.match(chrome, s.tree)
	}
	return p
}

func (p *preview) match(source, dest []*SyncNode) []*SyncNode {
	candidates := map[matchKey][]*SyncNode{}
	for _, n := range dest {
		k := key(n.Title, n.URL, true)
		candidates[k] = append(candidates[k], n)
	}
	result := make([]*SyncNode, 0, len(source))
	for _, n := range source {
		k := key(n.Title, n.URL, true)
		out := &SyncNode{Title: n.Title, URL: n.URL}
		if p.Direction == keepApp {
			out.AppID = n.AppID
		} else {
			out.ChromeID = n.ChromeID
		}
		var children []*SyncNode
		if matches := candidates[k]; len(matches) > 0 {
			matched := matches[0]
			candidates[k] = matches[1:]
			p.DeletedCount--
			if p.Direction == keepApp {
				out.ChromeID = matched.ChromeID
			} else {
				out.AppID = matched.AppID
			}
			children = matched.Children
		}
		if n.URL == nil {
			out.Children = p.match(n.Children, children)
		}
		result = append(result, out)
	}
	return result
}

func (s *syncSession) confirm() (any, error) {
	in := s.in
	p := s.preview()
	if r := s.receipt(); p.Fingerprint != in.Fingerprint || (r != nil && r.ConfirmationID == in.OperationID) {
		return &confirmation{Stale: true, Preview: p}, nil
	}
	if err := checkPlan(p.Tree, new(int), 0); err != nil {
		return nil, err
	}
	if err := s.register(); err != nil {
		return nil, err
	}
	rev := p.AppRevision
	if p.Direction == keepBrowser {
		if err := s.replaceTree(p.Tree); err != nil {
			return nil, err
		}
		rev = revision(p.Tree, true)
	}
	if err := s.saveMappings(p.Tree); err != nil {
		return nil, err
	}
	r := overwriteReceipt{
		ConfirmationID: in.OperationID, PairID: in.PairID, Direction: in.Direction,
		Fingerprint: in.Fingerprint, ChromeHash: chromeHash(in.ChromeTree), Revision: rev,
		DeletedCount: p.DeletedCount, Affected: p.Affected, Tree: p.Tree, AcceptedAt: time.Now().UnixMilli(),
	}
	return r.accepted(false), s.saveOperation(in.OperationID, r.AcceptedAt, r)
}

func checkPlan(nodes []*SyncNode, count *int, depth int) error {
	if depth > 100 {
		return Error("书签目录层级过深，无法保存")
	}
	for _, n := range nodes {
		*count++
		if *count > maxSyncNodes {
			return Error("同步书签数量超过限制")
		}
		if n.URL == nil {
			if err := checkPlan(n.Children, count, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

// Only IDs found under the locked root can be removed. Other profiles' pairs
// and mappings follow retained IDs or cascade with removed records.
func (s *syncSession) replaceTree(tree []*SyncNode) error {
	retained := map[int64]bool{}
	if err := s.writeChildren(tree, s.rootPath, retained); err != nil {
		return err
	}
	// An outer profile may move whole branches across an inner pair's
	// boundary. Prune only after all descendants have their final paths.
	if s.moved {
		if err := pruneMovedMappings(s.ctx, s.tx, s.owner, *s.in.AppRootBookmarkID, s.rootPath); err != nil {
			return err
		}
	}
	var obsolete []int64
	for id := range s.current {
		if !retained[id] {
			obsolete = append(obsolete, id)
		}
	}
	if len(obsolete) == 0 {
		return nil
	}
	s.changed = true
	_, err := s.tx.Exec(s.ctx, "DELETE FROM bookmark WHERE user_id=$1 AND bookmark_id=ANY($2)", s.owner, obsolete)
	return err
}

func (s *syncSession) writeChildren(nodes []*SyncNode, path string, retained map[int64]bool) error {
	for i, n := range nodes {
		sort := int64(i + 1)
		if n.AppID == nil {
			if err := s.insertNode(n, path, sort); err != nil {
				return err
			}
		} else {
			id := *n.AppID
			if s.current[id] == nil || retained[id] {
				return staleNode
			}
			retained[id] = true
			if err := s.updateNode(n, path, sort); err != nil {
				return err
			}
		}
		if err := s.writeChildren(n.Children, childPath(path, *n.AppID), retained); err != nil {
			return err
		}
	}
	return nil
}

func (s *syncSession) updateNode(n *SyncNode, path string, sort int64) error {
	if len(path) > 500 {
		return Error("Chrome 目录路径超过数据库长度限制：" + n.Title)
	}
	id := *n.AppID
	old := s.current[id]
	sameURL := old.URL == nil && n.URL == nil || old.URL != nil && n.URL != nil && *old.URL == *n.URL
	if s.paths[id] == path && s.sorts[id] == sort && old.Title == n.Title && sameURL {
		return nil
	}
	value := ""
	if n.URL != nil {
		value = *n.URL
	}
	search := SearchKey(n.Title, value)
	if len(search) > 65535 {
		return Error("Chrome 节点搜索索引超过数据库长度限制：" + n.Title)
	}
	tag, err := s.tx.Exec(s.ctx, `UPDATE bookmark SET path=$3,sort=$4,name=$5,url=$6,
 search_key=CASE WHEN name<>$5 OR url<>$6 THEN $7 ELSE search_key END
 WHERE user_id=$1 AND bookmark_id=$2 AND (path<>$3 OR sort<>$4 OR name<>$5 OR url<>$6)`, s.owner, id, path, sort, n.Title, value, search)
	s.changed = s.changed || tag.RowsAffected() > 0
	if s.paths[id] != path {
		s.moved = true
	}
	return err
}
