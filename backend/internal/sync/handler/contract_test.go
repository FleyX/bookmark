package handler

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/FleyX/bookmark/internal/apperr"
	"github.com/FleyX/bookmark/internal/sync/service"
)

func TestResponseContract(t *testing.T) {
	url := "https://example.invalid"
	tree := []*service.Node{{Title: "空", Children: []*service.Node{}}, {Title: "链接", URL: &url}}
	for _, tc := range []struct {
		result any
		want   string
	}{
		{service.MergeResult{PairID: "p", Tree: tree}, `{"pairId":"p","tree":[{"appId":null,"chromeId":null,"title":"空","url":null,"children":[]},{"appId":null,"chromeId":null,"title":"链接","url":"https://example.invalid","children":null}]}`},
		{service.State{Tree: []*service.Node{}}, `{"acceptedOperation":null,"appRevision":"","pairId":"","revision":"","tree":[]}`},
		{&service.Confirmation{Stale: true}, `{"stale":true,"replayed":false,"preview":null,"pairId":null,"operationId":null,"revision":null,"tree":null}`},
	} {
		got, err := response(tc.result)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(got)
		if err != nil || string(raw) != tc.want {
			t.Fatal(string(raw), err)
		}
	}
}

func TestInputContract(t *testing.T) {
	var body request
	if err := json.Unmarshal([]byte(`{"chromeTree":[],"tree":[null,{"children":[]},{"url":"link"}]}`), &body); err != nil {
		t.Fatal(err)
	}
	in := body.input()
	if in.ChromeTree == nil || in.Tree[0] != nil || in.Tree[1].Children == nil || in.Tree[2].Children != nil {
		t.Fatal(in)
	}
	r := httptest.NewRequest("POST", "/", strings.NewReader("{}"))
	_, err := (Handler{}).Handle(httptest.NewRecorder(), r, "apply", 1)
	if kind, msg := apperr.Classify(err); kind != apperr.Parameter || msg != "配对 id 不能为空" {
		t.Fatal(kind, msg)
	}
}
