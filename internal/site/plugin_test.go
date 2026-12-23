package site

import (
	"strings"
	"testing"
)

func TestSiteOrigin(t *testing.T) {
	for input, want := range map[string]string{
		"https://EXAMPLE.org:443/":       "https://example.org",
		"http://localhost:080":           "http://localhost",
		"http://127.0.0.1:4531":          "http://127.0.0.1:4531",
		"https://[0:0:0:0:0:0:0:1]:9443": "https://[::1]:9443",
		"https://例子.测试":                  "https://xn--fsqu00a.xn--0zwm56d",
	} {
		if got, err := siteOrigin(input); err != nil || got != want {
			t.Errorf("%s: got %q, %v", input, got, err)
		}
	}
	for _, input := range []string{"", "ftp://test", "https://", "https://test/a", "https://*.test", "https://test:65536",
		"https://user:secret@test", "https://test?", "https://test#", "https://test%2f", "https://test\".com", "http://[bad]"} {
		if _, err := siteOrigin(input); err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("expected sanitized error for %q", input)
		}
	}
}
