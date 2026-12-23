package domain

import (
	"net/url"
	"path"
	"strings"
)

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

func (s *Plan) Preview() *Preview {
	appRevision := Revision(s.Tree, false)
	p := &Preview{PairID: s.In.PairID, Direction: s.In.Direction, Fingerprint: s.fingerprint(appRevision), AppRevision: appRevision, Affected: s.Affected}
	chrome := chromeProjection(s.In.ChromeTree)
	if p.Direction == KeepApp {
		p.DeletedCount = len(s.Parents) - 1
		p.Tree = p.match(s.Tree, chrome)
	} else {
		p.DeletedCount = len(s.Current)
		p.Tree = p.match(chrome, s.Tree)
	}
	return p
}

func (p *Preview) match(source, dest []*SyncNode) []*SyncNode {
	candidates := map[matchKey][]*SyncNode{}
	for _, n := range dest {
		k := key(n.Title, n.URL, true)
		candidates[k] = append(candidates[k], n)
	}
	result := make([]*SyncNode, 0, len(source))
	for _, n := range source {
		k := key(n.Title, n.URL, true)
		out := &SyncNode{Title: n.Title, URL: n.URL}
		if p.Direction == KeepApp {
			out.AppID = n.AppID
		} else {
			out.ChromeID = n.ChromeID
		}
		var children []*SyncNode
		if matches := candidates[k]; len(matches) > 0 {
			matched := matches[0]
			candidates[k] = matches[1:]
			p.DeletedCount--
			if p.Direction == KeepApp {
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

func CheckPlan(nodes []*SyncNode, count *int, depth int) error {
	if depth > 100 {
		return Error("书签目录层级过深，无法保存")
	}
	for _, n := range nodes {
		*count++
		if *count > maxSyncNodes {
			return Error("同步书签数量超过限制")
		}
		if n.URL == nil {
			if err := CheckPlan(n.Children, count, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}
