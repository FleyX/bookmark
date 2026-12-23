package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthcheck(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		ready  bool
	}{
		{200, `{"code":1}`, true},
		{200, `{"code":0}`, false},
		{200, "<html>", false},
		{503, `{"code":1}`, false},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/bookmark/api/common/config/global" {
				t.Error(r.URL.Path)
			}
			w.WriteHeader(tc.status)
			io.WriteString(w, tc.body)
		}))
		err := healthcheck(t.Context(), server.URL)
		server.Close()
		if (err == nil) != tc.ready {
			t.Fatalf("%+v: %v", tc, err)
		}
	}
}
