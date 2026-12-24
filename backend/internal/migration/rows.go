package migration

import (
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	bookmarks "github.com/FleyX/bookmark/internal/bookmarks/service"
	syncservice "github.com/FleyX/bookmark/internal/sync/service"
)

var (
	invalid        = errors.New("字段格式或取值无效")
	conflict       = errors.New("关联记录归属不明或冲突")
	legacyPassword = regexp.MustCompile("^[0-9a-f]{40}$")
)

// 部分历史账号既未设置密码也未绑定 GitHub。保留空值，仅允许通过其他途径恢复访问。
func validLegacyCredentials(github int64, password string) bool {
	return (github == -1 || github > 0) && (password == "" || legacyPassword.MatchString(password))
}

func (t *transfer) user(r *sql.Rows) ([]any, error) {
	var id, github, created, login, version, status, admin, sync int64
	var name, email, icon, password string
	var active time.Time
	if r.Scan(&id, &github, &name, &email, &icon, &password, &created, &login, &version, &status, &admin, &active, &sync) != nil ||
		id <= 0 || strings.TrimSpace(name) == "" || strings.TrimSpace(email) == "" || active.IsZero() ||
		status < 0 || status > 1 || admin < 0 || admin > 1 || version < 0 || version >= 2147483647 {
		return nil, invalid
	}
	if !validLegacyCredentials(github, password) {
		return nil, errors.New("账号凭据或 GitHub 身份无效")
	}
	t.owners[id] = true
	return []any{id, github, name, email, icon, password, created, login, version, status, admin == 1, active, sync}, nil
}

func engine(r *sql.Rows) ([]any, error) {
	var id, user, checked int64
	var name, url, icon string
	if r.Scan(&id, &user, &checked, &name, &url, &icon) != nil || checked < 0 || checked > 1 {
		return nil, invalid
	}
	return []any{id, user, checked == 1, name, url, icon}, nil
}

func (t *transfer) config(r *sql.Rows) ([]any, error) {
	var code, value, description string
	if r.Scan(&code, &value, &description) != nil {
		return nil, invalid
	}
	switch code {
	case "pluginVersion":
		value = t.release.PluginVersion
	case "appVersion":
		value = t.release.AppVersion
	}
	return []any{code, value, description}, nil
}

func feedback(r *sql.Rows) ([]any, error) {
	var id int64
	var owner *int64
	var kind, content string
	if r.Scan(&id, &owner, &kind, &content) != nil {
		return nil, invalid
	}
	return []any{id, owner, kind, content}, nil
}

func (t *transfer) announcement(r *sql.Rows) ([]any, error) {
	var id, sender, created, start, end int64
	var title string
	var content *string
	if r.Scan(&id, &sender, &title, &content, &created, &start, &end) != nil {
		return nil, invalid
	}
	// A sender may have been permanently deleted. Never assign their ID again.
	t.next["users"] = max(t.next["users"], sender+1)
	return []any{id, sender, title, content, created, start, end}, nil
}

func notice(r *sql.Rows) ([]any, error) {
	var owner, id int64
	var status, date *int64
	if r.Scan(&owner, &id, &status, &date) != nil || status != nil && (*status < 0 || *status > 1) {
		return nil, invalid
	}
	return []any{owner, id, status, date}, nil
}

func (t *transfer) bookmark(r *sql.Rows) ([]any, error) {
	var id, owner, kind, sort, added, created, visits int64
	var path, name, url, icon string
	if r.Scan(&id, &owner, &path, &kind, &name, &url, &icon, &sort, &added, &created, &visits) != nil || id <= 0 || (kind != 0 && kind != 1) {
		return nil, invalid
	}
	if !t.owners[owner] {
		return nil, conflict
	}
	t.nodes[id] = &node{owner: owner, folder: kind == 1, path: path}
	t.next["bookmark"] = max(t.next["bookmark"], id+1)
	return []any{id, owner, path, kind, name, url, icon, sort, added, created, visits, bookmarks.SearchKey(name, url)}, nil
}

func (t *transfer) reference(owner, id int64) bool {
	t.next["bookmark"] = max(t.next["bookmark"], id+1)
	n := t.nodes[id]
	return id > 0 && id <= 2147483647 && t.owners[owner] && (n == nil || n.owner == owner)
}

func (t *transfer) pin(r *sql.Rows) ([]any, error) {
	var id, owner, b, sort, created int64
	if r.Scan(&id, &owner, &b, &sort, &created) != nil {
		return nil, invalid
	}
	if !t.reference(owner, b) {
		return nil, conflict
	}
	if t.nodes[b] == nil {
		fmt.Fprintf(&t.report, "跳过 Pin %d（书签 %d 已删除）\n", id, b)
		return nil, nil
	}
	if t.nodes[b].folder {
		return nil, invalid
	}
	return []any{id, owner, b, sort, created}, nil
}

type pair struct {
	owner, root      int64
	chrome           string
	deleted, receipt bool
}

func (t *transfer) pair(r *sql.Rows) ([]any, error) {
	var id, profile, chrome string
	var owner, root, created, updated int64
	var last, result *string
	var accepted *int64
	if r.Scan(&id, &owner, &profile, &chrome, &root, &created, &updated, &last, &accepted, &result) != nil {
		return nil, invalid
	}
	if !t.reference(owner, root) {
		return nil, conflict
	}
	history := syncservice.History{
		PairID: id, ProfileUUID: profile, ChromeRoot: chrome,
		OperationID: last, AcceptedAt: accepted, Result: result,
	}
	if !history.Valid(func(b int64) bool { return t.reference(owner, b) }) {
		return nil, errors.New("同步标识、历史回执或归属异常")
	}
	t.pairs[id] = pair{owner, root, chrome, t.nodes[root] == nil, last != nil}
	if t.nodes[root] == nil {
		fmt.Fprintf(&t.report, "跳过同步目录对（账号 %d 根目录 %d 已删除）\n", owner, root)
		return nil, nil
	}
	if !t.nodes[root].folder {
		return nil, invalid
	}
	return []any{id, owner, profile, chrome, root, created, updated, last, accepted, result}, nil
}

func (t *transfer) item(r *sql.Rows) ([]any, error) {
	var id, chrome string
	var b, created int64
	if r.Scan(&id, &b, &chrome, &created) != nil {
		return nil, invalid
	}
	p, ok := t.pairs[id]
	if !ok || !t.reference(p.owner, b) {
		return nil, conflict
	}
	if b == p.root || chrome == p.chrome || strings.TrimSpace(chrome) == "" {
		return nil, invalid
	}
	if p.deleted || t.nodes[b] == nil {
		reason := "节点已删除"
		if p.deleted {
			reason = "根目录已删除"
		}
		fmt.Fprintf(&t.report, "跳过映射（账号 %d 根目录 %d 节点 %d %s）\n", p.owner, p.root, b, reason)
		return nil, nil
	}
	return []any{p.owner, id, b, chrome, created}, nil
}
