package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/FleyX/bookmark/internal/bookmarks/service"
)

func TestTreeTieOrder(t *testing.T) {
	data, err := json.Marshal(bookmarkTree{"": {}, ".10": {}, ".2": {}, ".32": {}, ".31": {}, ".9": {}, ".30": {}})
	if err != nil || string(data) != `{"":[],".2":[],".9":[],".30":[],".31":[],".32":[],".10":[]}` {
		t.Fatal(string(data), err)
	}
}

func TestBookmarkEditURL(t *testing.T) {
	for _, tc := range []struct{ body, url string }{
		{`{"type":0}`, ""},
		{`{"type":0,"url":null}`, "existing"},
		{`{"type":0,"url":"new"}`, "new"},
	} {
		in, err := decodeBookmarkInput(json.NewDecoder(strings.NewReader(tc.body)))
		if err != nil {
			t.Fatal(err)
		}
		edit, err := in.Apply(&service.Node{URL: "existing"})
		if err != nil || edit.URL != tc.url {
			t.Errorf("%s: %+v %v", tc.body, edit, err)
		}
	}
	for _, bad := range []string{"null", "{}{}", "", `{"url":123}`} {
		if _, err := decodeBookmarkInput(json.NewDecoder(strings.NewReader(bad))); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestBookmarkProjection(t *testing.T) {
	now := int64(123)
	data, err := json.Marshal(nodeResponse(service.Node{ID: 1, Type: 1, AddTime: &now, CreateTime: &now}))
	if err != nil || string(data) != `{"bookmarkId":1,"type":1,"userId":null,"path":"","name":"","url":"","icon":"","iconUrl":null,"sort":0,"searchKey":"","addTime":"123","createTime":"123","visitNum":0,"children":null}` {
		t.Fatal(string(data), err)
	}
	data, err = json.Marshal(bookmarkPin{Created: now})
	if err != nil || string(data) != `{"id":0,"userId":0,"bookmarkId":0,"sort":0,"createDate":"123"}` {
		t.Fatal(string(data), err)
	}
}
