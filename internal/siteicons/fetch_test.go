package siteicons

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestImageValidation(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	var p, j bytes.Buffer
	png.Encode(&p, img)
	jpeg.Encode(&j, img, nil)
	webp, _ := base64.StdEncoding.DecodeString("UklGRjwAAABXRUJQVlA4IDAAAADQAQCdASoEAAQAAgA0JaACdLoB+AADsAD+8Oj3/yC5YXXI1/8gP+QH/ID/+PIAAAA=")
	wrap := func(data []byte) []byte {
		header := make([]byte, 22)
		header[2], header[4], header[6], header[7], header[18] = 1, 1, 1, 1, 22
		binary.LittleEndian.PutUint32(header[14:], uint32(len(data)))
		return append(header, data...)
	}
	dib := make([]byte, 44)
	dib[0], dib[4], dib[8], dib[12], dib[14], dib[43] = 40, 1, 2, 1, 32, 255
	for kind, data := range map[string][]byte{"png": p.Bytes(), "jpeg": j.Bytes(), "webp": webp, "png-ico": wrap(p.Bytes()), "bmp-ico": wrap(dib)} {
		out, err := png.Decode(bytes.NewReader(normalize(data)))
		if err != nil || out.Bounds().Dx() != 32 {
			t.Errorf("%s: %v", kind, err)
		}
	}
	if got := Inline("data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(j.Bytes())); !strings.HasPrefix(got, "data:image/png;base64,") || Inline(Default) != "" || Inline("data:image/png;base64,QUJD") != "" {
		t.Fatal("supplied icon validation")
	}
	var huge bytes.Buffer
	png.Encode(&huge, image.NewRGBA(image.Rect(0, 0, 1025, 1)))
	for _, data := range [][]byte{huge.Bytes(), p.Bytes()[:40], wrap(dib[:40]), wrap([]byte("not a PNG")), webp[:26], []byte("<svg/>"), []byte("GIF89a")} {
		if normalize(data) != nil {
			t.Errorf("accepted invalid image %x", data[:6])
		}
	}
}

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
		if b, _ := download(t.Context(), n.client(), u, maxPage); b != nil {
			t.Errorf("unexpected success %s", raw)
		}
	}
	if hits.Load() != 1 {
		t.Fatal(hits.Load())
	}
}

func TestDiscovery(t *testing.T) {
	var p bytes.Buffer
	png.Encode(&p, image.NewRGBA(image.Rect(0, 0, 1, 1)))
	var fallback atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			http.Redirect(w, r, "/dir/page", 302)
		case "/dir/page":
			fmt.Fprint(w, `<link href="broken" rel="SHORTCUT ICON"><link rel="apple-touch-icon" href="touch?x=1&amp;y=2">`)
		case "/dir/touch":
			if r.URL.Query().Get("y") == "2" {
				w.Write(p.Bytes())
			}
		case "/huge":
			w.(http.Flusher).Flush()
			w.Write(p.Bytes())
			fmt.Fprint(w, strings.Repeat(" ", maxIcon))
		case "/slow":
			<-r.Context().Done()
		case "/favicon.ico":
			if fallback.Load() {
				w.Write(p.Bytes())
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	n := network{true, net.DefaultResolver.LookupNetIP, (&net.Dialer{}).DialContext}
	c := n.client()
	target := func(path string) *url.URL { u, _ := url.Parse(server.URL + path); return u }
	if discover(t.Context(), c, target("/")) == nil {
		t.Error("redirect/relative touch icon")
	}
	if b, _ := download(t.Context(), c, target("/huge"), maxIcon); b != nil {
		t.Error("chunked oversized response")
	}
	if discover(t.Context(), c, target("/missing")) != nil {
		t.Error("unexpected icon")
	}
	fallback.Store(true)
	if discover(t.Context(), c, target("/missing")) == nil {
		t.Error("missing favicon")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if discover(ctx, c, target("/slow")) != nil || ctx.Err() == nil {
		t.Error("timeout")
	}
}
