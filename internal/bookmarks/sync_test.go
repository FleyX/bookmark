package bookmarks

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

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
}

func TestPairingRollback(t *testing.T) {
	ctx := t.Context()
	db := pairingDB(t)
	s := Service{DB: db}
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
}
