package site

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBackgroundRefresh(t *testing.T) {
	root, err := OpenFiles(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, tc := range []struct {
		metadata, image string
		status          int
		want            string
		ok              bool
	}{
		{`{"images":[{"url":"/picture"}]}`, "first", 200, "first", true},
		{`{"images":[]}`, "", 200, "first", false},
		{`{"images":[{"url":"https://example.invalid/picture"}]}`, "", 200, "first", false},
		{`{"images":[{"url":"/picture"}]}`, "unavailable", 503, "first", false},
		{`{"images":[{"url":"/picture"}]}`, "", 200, "first", false},
		{`{"images":[{"url":"/picture"}]}`, "updated", 200, "updated", true},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.RequestURI() {
			case "/HPImageArchive.aspx?format=js&idx=0&n=1":
				fmt.Fprint(w, tc.metadata)
			case "/picture":
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.image)
			default:
				t.Error("unexpected URL", r.URL)
				http.NotFound(w, r)
			}
		}))
		err := refresh(t.Context(), root, server.URL)
		server.Close()
		if (err == nil) != tc.ok {
			t.Errorf("unexpected refresh result: %v", err)
		}
		w := httptest.NewRecorder()
		Public(root)(w, httptest.NewRequest("GET", Background, nil))
		if w.Code != 200 || w.Body.String() != tc.want {
			t.Fatalf("background: %d %q", w.Code, w.Body.String())
		}
	}
}
