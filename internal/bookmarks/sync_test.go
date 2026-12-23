package bookmarks

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/FleyX/bookmark/internal/bookmarks/service"
	"github.com/FleyX/bookmark/internal/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Captured from the v1.6.0 HTTP endpoints. A folder's [] and a link's
// null children must survive both JSON persistence and revision calculation.
func TestJavaSyncRevisions(t *testing.T) {
	var in SyncInput
	if err := json.Unmarshal([]byte(`{
 "pairId":"50000000-0000-4000-9000-000000000000","profileUuid":"10000000-0000-4000-9000-000000000000",
 "chromeRootId":"1","appRootBookmarkId":20,"chromeRootTitle":"根","chromeRootParentId":"0","direction":"KEEP_APP",
 "chromeTree":[{"id":"2","title":"空🌿"},{"id":"3","title":"云端","url":"https://test.invalid"}]}`), &in); err != nil {
		t.Fatal(err)
	}
	parents := map[string]string{"1": ""}
	if err := validateChrome(in.ChromeTree, "1", parents, 0); err != nil {
		t.Fatal(err)
	}
	tree := chromeProjection(in.ChromeTree)
	for i, n := range tree {
		id := int64(21 + i)
		n.AppID = &id
	}
	s := syncSession{owner: 5, in: &in, rootPath: ".20", rootTitle: "根", parents: parents, tree: tree}
	p := s.preview()
	if p.DeletedCount != 0 || p.AppRevision != "87c957dff8d19c225940e6daab3e03e5da1d32a9db695c374633246e53b5d859" ||
		p.Fingerprint != "3bce6dad21c223232be5aa5d2c8723c4cf600886df2c84e66577a495abb3c7ed" ||
		revision(tree, true) != "9d0225662ca70c81f39f09af9fa361de00c8db94c2814752e8681b1232ed8ff1" {
		t.Fatalf("Java mismatch: %+v", p)
	}
	tree[0].ChromeID = nil
	if revision(tree, false) != p.AppRevision {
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
	if err := validateChrome(in.ChromeTree, "0", map[string]string{"0": ""}, 0); err != Error("Chrome 子树存在重复节点 id：1") {
		t.Fatal(err)
	}
}

func pairingDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("BOOKMARK_TEST_PAIR_DB")
	if dsn == "" {
		t.Skip("requires isolated pairing database")
	}
	if !strings.HasPrefix(dsn, "postgres://postgres:local-only@127.0.0.1:") {
		t.Fatal("requires pairing container")
	}
	ctx := t.Context()
	db, err := postgres.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	return db
}

// Inspect V7 in the writer's transaction, before the icon worker can claim a row.
func TestPairingIconQueue(t *testing.T) {
	ctx := t.Context()
	tx, err := pairingDB(t).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	s := syncSession{ctx: ctx, tx: tx}
	if err := tx.QueryRow(ctx, `INSERT INTO users(username,email,create_time,last_login_time)
 VALUES('pairicons','pairicons@test.invalid',0,0) RETURNING user_id`).Scan(&s.owner); err != nil {
		t.Fatal(err)
	}
	err = bindTree(tx).WithOwner(ctx, s.owner, func(w *service.Writer) error {
		s.writer = w
		url := "https://example.invalid/"
		n := &SyncNode{Title: "同步链接", URL: &url}
		if err := s.insertNode(n, "", 1); err != nil {
			t.Fatal(err)
		}
		check := func(wantIcon string, wantPending bool) {
			t.Helper()
			var icon string
			var pending bool
			if err := tx.QueryRow(ctx, "SELECT icon,icon_pending FROM bookmark WHERE bookmark_id=$1", *n.AppID).Scan(&icon, &pending); err != nil {
				t.Fatal(err)
			}
			if icon != wantIcon || pending != wantPending {
				t.Fatalf("icon=%q pending=%t, want %q %t", icon, pending, wantIcon, wantPending)
			}
		}
		check("", true)
		const saved = "/files/public/site-icons/example.png"
		if _, err := tx.Exec(ctx, "UPDATE bookmark SET icon=$2 WHERE bookmark_id=$1", *n.AppID, saved); err != nil {
			t.Fatal(err)
		}
		s.current = map[int64]*SyncNode{*n.AppID: n}
		n.Title = "保留图标"
		if err := s.replaceTree([]*SyncNode{n}); err != nil {
			t.Fatal(err)
		}
		check(saved, false)
		url = "https://EXAMPLE.invalid"
		if err := s.replaceTree([]*SyncNode{n}); err != nil {
			t.Fatal(err)
		}
		check("", true)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestPairingRollback(t *testing.T) {
	ctx := t.Context()
	db := pairingDB(t)
	s := NewService(db)
	var err error
	var owner, root int64
	if err = db.QueryRow(ctx, `INSERT INTO users(username,email,create_time,last_login_time,version)
 VALUES('pairrollback','pairrollback@test.invalid',0,0,2147483647) RETURNING user_id`).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(ctx, `INSERT INTO bookmark(user_id,path,type,name,url,sort,search_key,add_time,create_time)
 VALUES($1,'',1,'根','',1,'',0,0) RETURNING bookmark_id`, owner).Scan(&root); err != nil {
		t.Fatal(err)
	}
	before, err := s.Snapshot(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	title, parent := "根", "0"
	in := SyncInput{PairID: "50000000-0000-4000-9000-000000000000", ProfileUUID: "10000000-0000-4000-9000-000000000000", ChromeRootID: "1", AppRootBookmarkID: &root,
		ChromeTree: []*ChromeNode{{ID: "2", Title: &title}}, ChromeRootTitle: &title, ChromeRootParentID: &parent, Direction: keepBrowser, OperationID: "20000000-0000-4000-9000-000000000000"}
	p, err := s.Sync(ctx, owner, "overwrite/preview", &in)
	if err != nil {
		t.Fatal(err)
	}
	in.Fingerprint = p.(*preview).Fingerprint
	for _, action := range []string{"merge", "overwrite/confirm"} {
		if _, err := s.Sync(ctx, owner, action, &in); err == nil || !strings.Contains(err.Error(), "22003") {
			t.Fatalf("expected version overflow, got %v", err)
		}
		after, err := s.Snapshot(ctx, owner)
		if err != nil || !reflect.DeepEqual(before, after) {
			t.Fatalf("partial tree after %s: %v", action, err)
		}
		if _, err = s.Sync(ctx, owner, "state", &in); err != Error("同步目录对不存在") {
			t.Fatalf("pair survived %s: %v", action, err)
		}
	}

	// A V33 receipt is independent from the live tree. Import one directly
	// and make the next apply fail after saving its replacement.
	in.ChromeTree = []*ChromeNode{}
	if _, err := s.Sync(ctx, owner, "merge", &in); err != nil {
		t.Fatal(err)
	}
	const legacy = `{"operationId":"20000000-0000-4000-9000-000000000000","revision":"9d0225662ca70c81f39f09af9fa361de00c8db94c2814752e8681b1232ed8ff1","tree":[{"appId":21,"chromeId":"2","title":"空🌿","url":null,"children":[]},{"appId":22,"chromeId":"3","title":"云端","url":"https://test.invalid","children":null}],"acceptedAt":"1780000000123"}`
	if _, err = db.Exec(ctx, `UPDATE bookmark_sync_pair SET last_operation_id=$2,last_operation_accepted_at=1780000000123,last_operation_result=$3 WHERE pair_id=$1`, in.PairID, in.OperationID, legacy); err != nil {
		t.Fatal(err)
	}
	in.Tree = []*SubmittedNode{{Title: &title, ChromeID: &parent}}
	in.Revision = "obsolete"
	replay, err := s.Sync(ctx, owner, "apply", &in)
	if err != nil {
		t.Fatal(err)
	}
	var accepted acceptedOperation
	if err = json.Unmarshal([]byte(legacy), &accepted); err != nil || !reflect.DeepEqual(replay, accepted.response(true)) {
		t.Fatalf("legacy replay: %v %v", replay, err)
	}
	in.Revision = revision([]*SyncNode{}, true)
	in.OperationID = "30000000-0000-4000-9000-000000000000"
	if _, err = s.Sync(ctx, owner, "apply", &in); err == nil || !strings.Contains(err.Error(), "22003") {
		t.Fatalf("expected rollback after acceptance, got %v", err)
	}
	// Simulate a V33 mapping left behind by a move to a sibling folder.
	var outside int64
	if err = db.QueryRow(ctx, `INSERT INTO bookmark(user_id,path,type,name,url,sort,search_key,add_time,create_time)
 VALUES($1,'',1,'外部','',2,'',0,0) RETURNING bookmark_id`, owner).Scan(&outside); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, `INSERT INTO bookmark_sync_item(user_id,pair_id,app_bookmark_id,chrome_id,create_time)
 VALUES($1,$2,$3,$4,0)`, owner, in.PairID, outside, parent); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Sync(ctx, owner, "apply", &in); err != Error("应用书签不在当前同步目录内："+strconv.FormatInt(outside, 10)) {
		t.Fatalf("moved mapping: %v", err)
	}
	in.OperationID = accepted.OperationID
	state, err := s.Sync(ctx, owner, "state", &in)
	if err != nil {
		t.Fatal(err)
	}
	live := state.(map[string]any)
	if !reflect.DeepEqual(live["acceptedOperation"], &accepted) || live["revision"] != in.Revision || len(live["tree"].([]*SyncNode)) != 0 {
		t.Fatalf("partial apply: %+v", state)
	}
}

func TestApplyLimits(t *testing.T) {
	name, url := "链接", "https://example.invalid/"
	input := SyncInput{ChromeRootID: "root", Tree: make([]*SubmittedNode, 10000)}
	for i := range input.Tree {
		input.Tree[i] = &SubmittedNode{Title: &name, URL: &url}
	}
	s := syncSession{in: &input}
	if _, err := s.resolveTree(); err != nil {
		t.Fatal(err)
	}
	input.Tree = append(input.Tree, input.Tree[0])
	if _, err := s.resolveTree(); err != Error("同步书签数量超过限制") {
		t.Fatal(err)
	}
	input.Tree = nil
	for range 101 {
		input.Tree = []*SubmittedNode{{Title: &name, Children: input.Tree}}
	}
	if _, err := s.resolveTree(); err != Error("书签目录层级过深，无法保存") {
		t.Fatal(err)
	}
}

func TestApplyAssociations(t *testing.T) {
	id, other := int64(10), int64(11)
	title, cid, url := "目录", "folder", "https://example.invalid/"
	s := syncSession{current: map[int64]*SyncNode{id: {AppID: &id, ChromeID: &cid}, other: {AppID: &other, URL: &url}}}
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
		s.in = &SyncInput{ChromeRootID: "root"}
		if err := json.Unmarshal([]byte(tc.tree), &s.in.Tree); err != nil {
			t.Fatal(err)
		}
		if _, err := s.resolveTree(); err != tc.want {
			t.Errorf("%s: got %v, want %v", tc.tree, err, tc.want)
		}
	}
	s.in = &SyncInput{ChromeRootID: "root", Tree: []*SubmittedNode{{ChromeID: &cid, Title: &title, Children: []*SubmittedNode{{AppID: &other, Title: &title, URL: &url}}}},
		CopyAssociations: []*CopyAssociation{{AppBookmarkID: &other, ChromeID: "copy", ChromeParentID: cid}}}
	tree, err := s.resolveTree()
	if err != nil || *tree[0].AppID != id || *tree[0].Children[0].ChromeID != "copy" || s.current[other].ChromeID != nil {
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
	remove, ids, chrome := mappingChanges(map[int64]string{1: "keep", 2: "a", 3: "b", 4: "clear", 6: "outside"}, tree)
	slices.Sort(remove)
	if !slices.Equal(remove, []int64{2, 3, 4, 6}) || !slices.Equal(ids, []int64{2, 3, 5}) || !slices.Equal(chrome, []string{"b", "a", "new"}) {
		t.Fatalf("remove %v, insert %v %v", remove, ids, chrome)
	}
	remove, ids, chrome = mappingChanges(map[int64]string{1: "keep", 2: "b", 3: "a", 5: "new"}, tree)
	if len(remove)+len(ids)+len(chrome) != 0 {
		t.Fatal("unchanged bindings should not be rewritten")
	}
}

// Force a generic plan even on the first execution. A sibling
// with the same numeric prefix must never enter the projection or its receipt.
func TestPairingScope(t *testing.T) {
	ctx := t.Context()
	tx, err := pairingDB(t).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	in := SyncInput{PairID: "current", ProfileUUID: "profile", ChromeRootID: "root"}
	s := syncSession{ctx: ctx, tx: tx, in: &in, rootPath: ".71", parents: map[string]string{"taken": "root"}}
	if err := tx.QueryRow(ctx, `INSERT INTO users(username,email,create_time,last_login_time)
 VALUES ('scope','scope@test.invalid',0,0) RETURNING user_id`).Scan(&s.owner); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		`INSERT INTO bookmark(bookmark_id,user_id,path,type,name,url,sort,search_key,add_time,create_time) VALUES
 (71,$1,'',1,'root','',1,'',0,0),(710,$1,'',1,'peer','',2,'',0,0),
 (72,$1,'.71',1,'child','',1,'',0,0),(73,$1,'.71.72',1,'inside','',1,'',0,0),
 (74,$1,'.710',1,'outside','',1,'',0,0)`,
		`INSERT INTO bookmark_sync_pair(pair_id,user_id,profile_uuid,chrome_root_id,app_root_bookmark_id,create_time,update_time)
 VALUES ('peer',$1,'profile','other',710,0,0)`,
		`INSERT INTO bookmark_sync_item VALUES ($1,'peer',74,'taken',0)`,
	} {
		if _, err := tx.Exec(ctx, query, s.owner); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tx.Exec(ctx, "SET LOCAL plan_cache_mode=force_generic_plan"); err != nil {
		t.Fatal(err)
	}
	err = bindTree(tx).WithOwner(ctx, s.owner, func(w *service.Writer) error {
		s.writer = w
		return s.loadTree()
	})
	if err != nil || len(s.current) != 2 || s.current[72] == nil || s.current[73] == nil {
		t.Fatalf("scope %v: %v", s.current, err)
	}
	if err := s.checkScope("apply"); err != Error("同步目录范围重叠，请先移开重叠目录") {
		t.Fatalf("accepted a peer binding: %v", err)
	}
	in.ProfileUUID = "different"
	if err := s.checkScope("apply"); err != nil {
		t.Fatal(err)
	}
}
