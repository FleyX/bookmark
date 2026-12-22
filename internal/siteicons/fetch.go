// Package siteicons discovers and validates website icons outside bookmark transactions.
package siteicons

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const (
	maxPage  = 512 << 10
	maxIcon  = 1 << 20
	maxLinks = 6
	timeout  = 8 * time.Second
)

// IsGlobalUnicast includes private, shared and special-purpose networks.
// Also exclude transition addresses that can tunnel an embedded IPv4 target.
var special = func() []netip.Prefix {
	var list []netip.Prefix
	for _, cidr := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24",
		"198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		"2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20",
	} {
		list = append(list, netip.MustParsePrefix(cidr))
	}
	return list
}()

func external(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" || (ip.Is6() && ip.As16()[0]&0xe0 != 0x20) {
		return false
	}
	for _, prefix := range special {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

var denied = errors.New("禁止访问该图标地址")

type network struct {
	allowPrivate bool
	lookup       func(context.Context, string, string) ([]netip.Addr, error)
	dial         func(context.Context, string, string) (net.Conn, error)
}

func (n network) connect(ctx context.Context, network, address string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	ips, err := n.lookup(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	// Check the whole answer, then dial only a checked literal. No proxy,
	// second DNS resolution or redirect can bypass this path.
	for _, ip := range ips {
		if !n.allowPrivate && !external(ip) {
			return nil, denied
		}
	}
	for _, ip := range ips {
		conn, err := n.dial(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
	}
	return nil, errors.New("图标站点连接失败")
}

func (n network) client() *http.Client {
	return &http.Client{
		Transport: &http.Transport{DialContext: n.connect, DisableKeepAlives: true, MaxResponseHeaderBytes: 32 << 10, DisableCompression: true},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 4 || !validURL(req.URL) {
				return denied
			}
			req.Header.Del("Referer")
			return nil
		},
	}
}

func validURL(u *url.URL) bool {
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	return (u.Scheme == "http" || u.Scheme == "https") && host != "" && u.User == nil && !strings.HasSuffix(host, ".invalid") && host != "invalid"
}

func download(ctx context.Context, c *http.Client, u *url.URL, limit int64) ([]byte, *url.URL) {
	if !validURL(u) {
		return nil, u
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, u
	}
	res, err := c.Do(req)
	if err != nil {
		return nil, u
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || res.ContentLength > limit {
		return nil, res.Request.URL
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, res.Request.URL
	}
	return data, res.Request.URL
}

func candidates(page []byte, final *url.URL) []*url.URL {
	base := final
	var links []*url.URL
	tokens := html.NewTokenizer(bytes.NewReader(page))
	for len(links) < maxLinks {
		kind := tokens.Next()
		if kind == html.ErrorToken {
			break
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		tag := tokens.Token()
		if tag.Data != "link" && tag.Data != "base" {
			continue
		}
		var href, rel string
		for _, a := range tag.Attr {
			switch a.Key {
			case "href":
				href = strings.TrimSpace(a.Val)
			case "rel":
				rel = strings.ToLower(a.Val)
			}
		}
		if href == "" {
			continue
		}
		u, err := base.Parse(href)
		if err != nil || !validURL(u) {
			continue
		}
		if tag.Data == "base" {
			if base == final {
				base = u
			}
			continue
		}
		for _, r := range strings.Fields(rel) {
			if r == "icon" || r == "apple-touch-icon" || r == "apple-touch-icon-precomposed" {
				links = append(links, u)
				break
			}
		}
	}
	return append(links, final.ResolveReference(&url.URL{Path: "/favicon.ico"}))
}

func discover(ctx context.Context, c *http.Client, u *url.URL) []byte {
	page, final := download(ctx, c, u, maxPage)
	var tried []string
	for _, link := range candidates(page, final) {
		if ctx.Err() != nil {
			break
		}
		if slices.Contains(tried, link.String()) {
			continue
		}
		tried = append(tried, link.String())
		data, _ := download(ctx, c, link, maxIcon)
		if result := normalize(data); result != nil {
			return result
		}
	}
	return nil
}
