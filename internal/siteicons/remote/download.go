package remote

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"time"

	"github.com/FleyX/bookmark/internal/siteicons/domain"
)

func NewClient(allowPrivate bool) Client {
	var dialer net.Dialer
	n := network{allowPrivate, net.DefaultResolver.LookupNetIP, dialer.DialContext}
	return Client{n.client()}
}

type Client struct{ client *http.Client }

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
			if len(via) > 4 || !domain.ValidURL(req.URL) {
				return denied
			}
			req.Header.Del("Referer")
			return nil
		},
	}
}

func (c Client) Download(ctx context.Context, u *url.URL, limit int64) ([]byte, *url.URL) {
	if !domain.ValidURL(u) {
		return nil, u
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, u
	}
	res, err := c.client.Do(req)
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
