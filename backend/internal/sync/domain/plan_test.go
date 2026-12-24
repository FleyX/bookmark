package domain

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestSyncIDLengthInUTF16Units(t *testing.T) {
	const pair = "50000000-0000-4000-9000-000000000000"
	root := int64(1)
	in := SyncInput{PairID: pair, ProfileUUID: pair, AppRootBookmarkID: &root,
		ChromeRootID: strings.Repeat("🌿", 127) + "根"}
	if msg := in.FormError("unpair"); msg != "" {
		t.Fatalf("255 UTF-16 units rejected: %s", msg)
	}
	in.ChromeRootID += "A"
	if msg := in.FormError("unpair"); msg != "Chrome 根目录 id 不能超过 255 个字符" {
		t.Fatalf("unexpected result for 256 UTF-16 units: %q", msg)
	}
}

// Captured from the v1.6.0 HTTP endpoints. A folder's [] and a link's
// null children must survive both JSON persistence and revision calculation.
func TestSyncRevisionCompatibility(t *testing.T) {
	var in SyncInput
	if err := json.Unmarshal([]byte(`{
 "pairId":"50000000-0000-4000-9000-000000000000","profileUuid":"10000000-0000-4000-9000-000000000000",
 "chromeRootId":"1","appRootBookmarkId":20,"chromeRootTitle":"根","chromeRootParentId":"0","direction":"KEEP_APP",
 "chromeTree":[{"id":"2","title":"空🌿"},{"id":"3","title":"云端","url":"https://test.invalid"}]}`), &in); err != nil {
		t.Fatal(err)
	}
	parents := map[string]string{"1": ""}
	if err := ValidateChrome(in.ChromeTree, "1", parents, 0); err != nil {
		t.Fatal(err)
	}
	tree := chromeProjection(in.ChromeTree)
	for i, n := range tree {
		id := int64(21 + i)
		n.AppID = &id
	}
	s := Plan{Owner: 5, In: &in, RootPath: ".20", RootTitle: "根", Parents: parents, Tree: tree}
	p := s.Preview()
	if p.DeletedCount != 0 || p.AppRevision != "87c957dff8d19c225940e6daab3e03e5da1d32a9db695c374633246e53b5d859" ||
		p.Fingerprint != "3bce6dad21c223232be5aa5d2c8723c4cf600886df2c84e66577a495abb3c7ed" ||
		Revision(tree, true) != "9d0225662ca70c81f39f09af9fa361de00c8db94c2814752e8681b1232ed8ff1" {
		t.Fatalf("sync plan mismatch: %+v", p)
	}
	tree[0].ChromeID = nil
	if Revision(tree, false) != p.AppRevision {
		t.Fatal("mapping changed application revision")
	}
}

func TestSyncMatching(t *testing.T) {
	for _, tc := range []struct{ source, target string }{
		{"https://EXAMPLE.invalid", "https://example.invalid/"},
		{"HTTP://User@EXAMPLE.invalid:80/a/../b/%2F?q=a#f", "http://User@example.invalid:80/b/%2F?q=a#f"},
		{"https://example.invalid/a/./b/..", "https://example.invalid/a/"},
		{"mailto:A@example.invalid", "mailto:A@example.invalid"},
		{"bad path", "bad path"},
	} {
		if got := canonicalURL(tc.source); got != tc.target {
			t.Errorf("%s => %s", tc.source, got)
		}
		if tc.source != tc.target && key("a", &tc.source, false) == key("a", &tc.target, false) {
			t.Fatal("merge must use exact URL")
		}
	}
	var in SyncInput
	if err := json.Unmarshal([]byte(`{"chromeTree":[{"id":"1","title":"文件夹","children":[{"id":"1","title":"重复"}]}]}`), &in); err != nil {
		t.Fatal(err)
	}
	if err := ValidateChrome(in.ChromeTree, "0", map[string]string{"0": ""}, 0); err != Error("Chrome 子树存在重复节点 id：1") {
		t.Fatal(err)
	}
}

func TestApplyLimits(t *testing.T) {
	name, url := "链接", "https://example.invalid/"
	input := SyncInput{ChromeRootID: "root", Tree: make([]*SubmittedNode, 10000)}
	for i := range input.Tree {
		input.Tree[i] = &SubmittedNode{Title: &name, URL: &url}
	}
	s := Plan{In: &input}
	if _, err := s.ResolveTree(); err != nil {
		t.Fatal(err)
	}
	input.Tree = append(input.Tree, input.Tree[0])
	if _, err := s.ResolveTree(); err != Error("同步书签数量超过限制") {
		t.Fatal(err)
	}
	input.Tree = nil
	for range 101 {
		input.Tree = []*SubmittedNode{{Title: &name, Children: input.Tree}}
	}
	if _, err := s.ResolveTree(); err != Error("书签目录层级过深，无法保存") {
		t.Fatal(err)
	}
}

func TestApplyAssociations(t *testing.T) {
	id, other := int64(10), int64(11)
	title, cid, url := "目录", "folder", "https://example.invalid/"
	s := Plan{Current: map[int64]*SyncNode{id: {AppID: &id, ChromeID: &cid}, other: {AppID: &other, URL: &url}}}
	for _, tc := range []struct {
		tree string
		want Error
	}{
		{`[{"appId":10,"title":"目录"},{"chromeId":"folder","title":"重复"}]`, "同步子树存在重复 Chrome 节点 id：folder"},
		{`[{"appId":10,"title":"目录","children":[{"appId":10,"title":"重复"}]}]`, "同步子树存在重复应用书签 id：10"},
		{`[{"chromeId":"root","title":"重复"}]`, "同步子树存在重复 Chrome 节点 id：root"},
		{`[{"appId":11,"chromeId":"folder","title":"错配"}]`, "Chrome 节点已绑定到其他应用书签：folder"},
		{`[{"appId":11,"title":"错配"}]`, "书签类型与现有应用记录不一致：错配"},
		{`[{"title":"链接","url":"","children":[{"title":"目录"}]}]`, "书签节点不能包含子节点：链接"},
	} {
		s.In = &SyncInput{ChromeRootID: "root"}
		if err := json.Unmarshal([]byte(tc.tree), &s.In.Tree); err != nil {
			t.Fatal(err)
		}
		if _, err := s.ResolveTree(); err != tc.want {
			t.Errorf("%s: got %v, want %v", tc.tree, err, tc.want)
		}
	}
	s.In = &SyncInput{ChromeRootID: "root", Tree: []*SubmittedNode{{ChromeID: &cid, Title: &title, Children: []*SubmittedNode{{AppID: &other, Title: &title, URL: &url}}}},
		CopyAssociations: []*CopyAssociation{{AppBookmarkID: &other, ChromeID: "copy", ChromeParentID: cid}}}
	tree, err := s.ResolveTree()
	if err != nil || *tree[0].AppID != id || *tree[0].Children[0].ChromeID != "copy" || s.Current[other].ChromeID != nil {
		t.Fatalf("resolve: %v %v", tree, err)
	}
}

func TestMappingChanges(t *testing.T) {
	node := func(id int64, chrome string) *SyncNode {
		n := &SyncNode{AppID: &id}
		if chrome != "" {
			n.ChromeID = &chrome
		}
		return n
	}
	root := node(1, "keep")
	root.Children = []*SyncNode{node(2, "b"), node(3, "a"), node(4, ""), node(5, "new")}
	tree := []*SyncNode{root}
	remove, ids, chrome := MappingChanges(map[int64]string{1: "keep", 2: "a", 3: "b", 4: "clear", 6: "outside"}, tree)
	slices.Sort(remove)
	if !slices.Equal(remove, []int64{2, 3, 4, 6}) || !slices.Equal(ids, []int64{2, 3, 5}) || !slices.Equal(chrome, []string{"b", "a", "new"}) {
		t.Fatalf("remove %v, insert %v %v", remove, ids, chrome)
	}
	remove, ids, chrome = MappingChanges(map[int64]string{1: "keep", 2: "b", 3: "a", 5: "new"}, tree)
	if len(remove)+len(ids)+len(chrome) != 0 {
		t.Fatal("unchanged bindings should not be rewritten")
	}
}

func TestScope(t *testing.T) {
	root := int64(7)
	in := SyncInput{PairID: "current", ProfileUUID: "one", ChromeRootID: "root", AppRootBookmarkID: &root}
	plan := Plan{In: &in, RootPath: ".7", Parents: map[string]string{"child": "root"}}
	peer := Pair{Profile: Profile{PairID: "peer", ProfileUUID: "one", Root: 70}, Path: ".70", ChromeRoot: "other"}
	peers, err := plan.CheckScope("merge", []Pair{peer})
	if err != nil || !slices.Equal(peers, []string{"peer"}) {
		t.Fatal(peers, err)
	}
	peer.ChromeRoot = "child"
	if _, err = plan.CheckScope("apply", []Pair{peer}); err != Overlap {
		t.Fatal(err)
	}
	peer.ChromeRoot = "other"
	peer.Path = ".7.70"
	if _, err = plan.CheckScope("apply", []Pair{peer}); err != Overlap {
		t.Fatal(err)
	}
	in.ReplacementPairID = &peer.PairID
	if peers, err = plan.CheckScope("overwrite/preview", []Pair{peer}); err != nil || len(peers) != 0 {
		t.Fatal(peers, err)
	}
	peer.ProfileUUID = "two"
	if _, err = plan.CheckScope("overwrite/preview", []Pair{peer}); err != Error("待替换配对与当前 Chrome 配置文件不匹配") {
		t.Fatal(err)
	}
	in.ReplacementPairID = nil
	if peers, err = plan.CheckScope("overwrite/preview", []Pair{peer}); err != nil || len(peers) != 0 || !slices.Equal(plan.Affected, []Profile{peer.Profile}) {
		t.Fatal(peers, err, plan.Affected)
	}
}

func TestMergeCopyBeforeTitleMatch(t *testing.T) {
	a, b := int64(3), int64(4)
	title := "同名"
	first := &SyncNode{AppID: &a, Title: title, Children: []*SyncNode{}}
	second := &SyncNode{AppID: &b, Title: title, Children: []*SyncNode{}}
	copy := &CopyAssociation{AppBookmarkID: &b, ChromeID: "copy", ChromeParentID: "root"}
	plan := Plan{
		In:   &SyncInput{ChromeTree: []*ChromeNode{{ID: "copy", Title: &title}, {ID: "other", Title: &title}}, CopyAssociations: []*CopyAssociation{copy, copy}},
		Tree: []*SyncNode{first, second}, Current: map[int64]*SyncNode{a: first, b: second},
		Parents: map[string]string{"copy": "root", "other": "root"},
	}
	if err := plan.Merge(); err != Error("复制条目对应关系存在重复项") {
		t.Fatal(err)
	}
	plan.In.CopyAssociations = plan.In.CopyAssociations[:1]
	if err := plan.Merge(); err != nil || len(plan.Tree) != 2 || *first.ChromeID != "other" || *second.ChromeID != "copy" {
		t.Fatal(plan.Tree, err)
	}
}
