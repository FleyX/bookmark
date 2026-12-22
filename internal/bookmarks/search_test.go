package bookmarks

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSearchKey(t *testing.T) {
	for name, want := range map[string]string{
		"项目标题":                 "项目标题||xiangmubiaoti||xmbt",
		"GitHub API 2.0 中文测试!": "github api 2.0 中文测试!||GitHubAPI2.0zhongwenceshi!||G.0zwcs!",
		"中文 ABC Def-123!_2 测试": "中文 abc def-123!_2 测试||zhongwenABCDef-123!_2ceshi||zwA-1!_2cs",
		"JS/TS • Go 语言":        "js/ts • go 语言||JS/TS•Goyuyan||J/T•Gyy",
		"🐶测试":                  "🐶测试||🐶ceshi||🐶cs",
		"绿色旅行":                 "绿色旅行||lüselüxing||lslx",
		"签签世界":                 "签签世界||qianqianshijie||qqsj",
		"a\tb":                 "a\tb||ab||ab",
	} {
		if got := SearchKey(name, ""); got != want {
			t.Errorf("%q got %q, want %q", name, got, want)
		}
	}
	url := strings.Repeat("a", 48) + "🐶"
	if got := SearchKey("A", url+"tail"); got != "a||A||A||"+url {
		t.Fatal(got)
	}
}

func TestTreeTieOrder(t *testing.T) {
	data, err := json.Marshal(Tree{"": {}, ".10": {}, ".2": {}, ".32": {}, ".31": {}, ".9": {}, ".30": {}})
	if err != nil || string(data) != `{"":[],".2":[],".9":[],".30":[],".31":[],".32":[],".10":[]}` {
		t.Fatal(string(data), err)
	}
}
