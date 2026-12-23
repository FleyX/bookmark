package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/FleyX/bookmark/internal/api"
)

func TestProxySettings(t *testing.T) {
	t.Setenv("GITHUB_CLIENT_ID", "public-id")
	t.Setenv("GITHUB_SECRET", "private-secret")
	for _, tc := range []struct {
		host, port string
		enabled    bool
	}{
		{"", "", false}, {"private.host", " ", false}, {"", "3128", false}, {"private.host", "3128", true},
	} {
		t.Setenv("PROXY_IP", tc.host)
		t.Setenv("PROXY_PORT", tc.port)
		github, err := newGitHub()
		if err != nil || (github.Transport != nil) != tc.enabled {
			t.Fatalf("unexpected transport setting: %v", err)
		}
		handler := api.API{Accounts: newAccountHandler(nil, github), GlobalConfig: func(context.Context) (map[string]string, error) {
			return map[string]string{"githubClientId": "stale", "pluginVersion": "stale"}, nil
		}}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", "/bookmark/api/common/config/global", nil))
		expected := fmt.Sprintf(`{"code":1,"message":null,"data":{"proxyExist":%t,"bingImgSrc":"/files/public/bing.jpg","map":{"githubClientId":"public-id","pluginVersion":""}}}`, tc.enabled)
		var got, want any
		if json.Unmarshal(w.Body.Bytes(), &got) != nil || json.Unmarshal([]byte(expected), &want) != nil || !reflect.DeepEqual(got, want) {
			t.Fatal("unexpected public configuration or private configuration exposed")
		}
	}
	t.Setenv("PROXY_IP", "private.host")
	for _, port := range []string{"0", "65536", "private-port"} {
		t.Setenv("PROXY_PORT", port)
		if _, err := newAccounts(nil); err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal("expected sanitized proxy configuration error")
		}
	}
}

func TestGitHubProxy(t *testing.T) {
	// Serve the token response inside a local CONNECT tunnel. Reject the
	// second tunnel so no database or external service is needed.
	fixture := httptest.NewTLSServer(http.NotFoundHandler())
	defer fixture.Close()
	var profileRequested atomic.Bool
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "CONNECT" {
			t.Error("expected HTTPS tunnel")
			w.WriteHeader(400)
			return
		}
		switch r.Host {
		case "github.com:443":
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			defer conn.Close()
			fmt.Fprint(conn, "HTTP/1.1 200 OK\r\n\r\n")
			tunnel := tls.Server(conn, fixture.TLS)
			defer tunnel.Close()
			req, err := http.ReadRequest(bufio.NewReader(tunnel))
			if err != nil || req.URL.Path != "/login/oauth/access_token" || req.FormValue("code") != "test-code" {
				t.Error("unexpected token request")
				return
			}
			fmt.Fprint(tunnel, "HTTP/1.1 200 OK\r\nConnection: close\r\n\r\n"+`{"access_token":"fake-token"}`)
		case "api.github.com:443":
			profileRequested.Store(true)
			http.Error(w, "private proxy error", http.StatusBadGateway)
		default:
			t.Error("unexpected CONNECT target")
			w.WriteHeader(400)
		}
	}))
	defer proxy.Close()
	host, port, _ := net.SplitHostPort(proxy.Listener.Addr().String())
	t.Setenv("PROXY_IP", host)
	t.Setenv("PROXY_PORT", port)
	t.Setenv("GITHUB_CLIENT_ID", "test-id")
	t.Setenv("GITHUB_SECRET", "test-secret")
	github, err := newGitHub()
	if err != nil {
		t.Fatal(err)
	}
	transport := github.Transport.(*http.Transport)
	transport.TLSClientConfig = fixture.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	transport.TLSClientConfig.ServerName = "example.com"
	dial := transport.DialContext
	transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr != proxy.Listener.Addr().String() {
			t.Error("unexpected direct connection")
			return nil, fmt.Errorf("blocked outbound dial")
		}
		return dial(ctx, network, addr)
	}
	s := newAccountHandler(nil, github)
	if _, err := s.OAuth(t.Context(), "github", "test-code", false); err == nil || err.Error() != "登录异常，请稍后重试" {
		t.Fatal("expected sanitized profile request failure")
	}
	if !profileRequested.Load() {
		t.Fatal("missing profile tunnel")
	}
}
