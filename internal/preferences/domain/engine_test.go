package domain

import (
	"strings"
	"testing"
)

func TestEngineTemplate(t *testing.T) {
	for _, tc := range []struct {
		url   string
		valid bool
	}{
		{"https://example.invalid/search?q=%s", true},
		{"HTTP://localhost:8080/%s", true},
		{"http://[::1]/?q=%s", true},
		{"http://[fe80::1%25eth0]/?q=%s", false},
		{"https://example.invalid/路径/%s", true},
		{"file:///tmp/%s", false},
		{"https://example.invalid/?q=%s %s", false},
		{"https://example.invalid/?q=%s&arg=%GG", false},
		{"https://example.invalid/", false},
		{"https://bad_host/%s", false},
	} {
		e := Engine{Name: "搜索", Icon: "icon-qita", URL: tc.url}
		if (e.Validate() == nil) != tc.valid {
			t.Errorf("unexpected template validation: %s", tc.url)
		}
	}
	e := Engine{Name: strings.Repeat("😀", 10), Icon: "icon-qita", URL: "https://example.invalid/%s"}
	if err := e.Validate(); err != nil {
		t.Fatal(err)
	}
	e.Name += "x"
	if e.Validate() == nil {
		t.Fatal("Java length is measured in UTF-16 code units")
	}
}

func TestDefaultEngines(t *testing.T) {
	engines := Defaults()
	if len(engines) != 3 {
		t.Fatalf("unexpected defaults: %+v", engines)
	}
	for i, e := range engines {
		if err := e.Validate(); err != nil {
			t.Errorf("%s: %v", e.Name, err)
		}
		if (e.CanDelete() != nil) != (i == 0) {
			t.Errorf("unexpected deletion rule for %s", e.Name)
		}
	}
}
