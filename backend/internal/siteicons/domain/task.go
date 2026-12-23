package domain

import (
	"net/url"
	"strings"
)

type Task struct {
	ID, Owner int64
	Target    string
}

func (t Task) Host() string {
	if u, err := url.Parse(t.Target); err == nil && ValidURL(u) {
		return strings.ToLower(u.Host)
	}
	return ""
}

func ValidURL(u *url.URL) bool {
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	return (u.Scheme == "http" || u.Scheme == "https") && host != "" && u.User == nil && !strings.HasSuffix(host, ".invalid") && host != "invalid"
}
