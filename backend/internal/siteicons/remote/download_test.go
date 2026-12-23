package remote

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"sync/atomic"
	"testing"
)

func TestAccessPolicy(t *testing.T) {
	for _, raw := range []string{"127.0.0.1", "10.1.1.1", "169.254.169.254", "192.168.0.1", "172.16.0.1", "100.64.0.1", "0.0.0.0", "::1", "::ffff:127.0.0.1", "fc00::1", "fe80::1", "64:ff9b::a00:1", "2002:7f00:1::", "224.0.0.1"} {
		if external(netip.MustParseAddr(raw)) {
			t.Error(raw)
		}
	}
	for _, raw := range []string{"8.8.8.8", "2606:4700:4700::1111"} {
		if !external(netip.MustParseAddr(raw)) {
			t.Error(raw)
		}
	}
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Redirect(w, r, "http://internal.test/private", 302)
	}))
	defer server.Close()
	public := netip.MustParseAddr("8.8.8.8")
	private := netip.MustParseAddr("127.0.0.1")
	n := network{lookup: func(ctx context.Context, network, host string) ([]netip.Addr, error) {
		switch host {
		case "mixed.test":
			return []netip.Addr{public, private}, nil
		case "external.test":
			return []netip.Addr{public}, nil
		}
		return []netip.Addr{private}, nil
	}, dial: func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr != "8.8.8.8:80" {
			t.Errorf("unapproved dial %s", addr)
		}
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}}
	for _, raw := range []string{"http://mixed.test", "http://external.test", "http://internal.test", server.URL, "file:///tmp", "http://user@external.test"} {
		u, _ := url.Parse(raw)
		if b, _ := (Client{n.client()}).Download(t.Context(), u, 512<<10); b != nil {
			t.Errorf("unexpected success %s", raw)
		}
	}
	if hits.Load() != 1 {
		t.Fatal(hits.Load())
	}
}
