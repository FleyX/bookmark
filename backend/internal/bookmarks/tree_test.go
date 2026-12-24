package bookmarks

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/FleyX/bookmark/cmd/bookmark/wiring"
	"github.com/FleyX/bookmark/internal/bookmarks/service"
	"github.com/FleyX/bookmark/internal/postgres"
)

// Run only on the disposable matrix in scripts/integration/verify-bookmarks.sh tree.
func TestPostgresTree(t *testing.T) {
	dsn := os.Getenv("BOOKMARK_TEST_TREE_DB")
	if dsn == "" {
		t.Skip("requires isolated tree database")
	}
	if !strings.HasPrefix(dsn, "postgres://postgres:local-only@127.0.0.1:") {
		t.Fatal("requires matrix container")
	}
	ctx := t.Context()
	db, err := postgres.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tree := wiring.Bookmarks(db)
	var owner int64
	// Force failure at the final version update, after sibling sorts, subtree
	// paths and the parent have all changed.
	if err := db.QueryRow(ctx, `INSERT INTO users(username,email,create_time,last_login_time,version)
 VALUES ('rollback','rollback@test.invalid',0,0,2147483647) RETURNING user_id`).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	exec := func(sql string) {
		t.Helper()
		if _, err := db.Exec(ctx, sql, owner); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO bookmark(user_id,bookmark_id,path,type,name,url,sort,search_key,add_time,create_time) VALUES
 ($1,90000001,'',1,'源','',1,'',0,0),
 ($1,900000010,'',1,'目标','',2,'',0,0),
 ($1,90000002,'.90000001',0,'子节点','',1,'',0,0),
 ($1,90000003,'.900000010',0,'同前缀','',1,'',0,0)`)
	read := func() service.Snapshot {
		t.Helper()
		snap, err := tree.Snapshot(ctx, owner)
		if err != nil {
			t.Fatal(err)
		}
		return snap
	}
	root, target := "", ".900000010"
	m := service.Move{BookmarkID: 90000001, SourcePath: &root, TargetPath: &target, Sort: 1}
	before := read()
	if err := tree.Move(ctx, owner, m); err == nil || !reflect.DeepEqual(read(), before) {
		t.Fatal("failed move was partially committed")
	}
	exec("UPDATE users SET version=0 WHERE user_id=$1")
	if err := tree.Move(ctx, owner, m); err != nil {
		t.Fatal(err)
	}
	moved := read()
	if moved.Version != 1 || moved.Tree[target][1].ID != 90000003 || moved.Tree[target+".90000001"][0].ID != 90000002 {
		t.Fatal(moved)
	}
	// The inner pair follows the moved root. Only the outer pair loses the
	// branch. A second owner has a legacy orphan with the same path prefix.
	exec(`INSERT INTO bookmark_sync_pair(pair_id,user_id,profile_uuid,chrome_root_id,app_root_bookmark_id,create_time,update_time) VALUES
 ('inner',$1,'a','root',90000001,0,0),('outer',$1,'b','root',900000010,0,0)`)
	exec(`INSERT INTO bookmark_sync_item VALUES
 ($1,'inner',90000002,'inside',0),($1,'outer',90000001,'branch',0),
 ($1,'outer',90000002,'child',0),($1,'outer',90000003,'sibling',0)`)
	var other int64
	if err := db.QueryRow(ctx, `INSERT INTO users(username,email,create_time,last_login_time)
 VALUES ('othermove','othermove@test.invalid',0,0) RETURNING user_id`).Scan(&other); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO bookmark(user_id,bookmark_id,path,type,name,url,sort,search_key,add_time,create_time) VALUES
 ($1,90000004,'',1,'other','',1,'',0,0),($1,90000005,'.90000001',0,'orphan','',1,'',0,0)`,
		`INSERT INTO bookmark_sync_pair(pair_id,user_id,profile_uuid,chrome_root_id,app_root_bookmark_id,create_time,update_time)
 VALUES ('peer',$1,'c','root',90000004,0,0)`,
		`INSERT INTO bookmark_sync_item VALUES ($1,'peer',90000005,'orphan',0)`,
	} {
		if _, err := db.Exec(ctx, q, other); err != nil {
			t.Fatal(err)
		}
	}
	peer, err := tree.Snapshot(ctx, other)
	if err != nil {
		t.Fatal(err)
	}
	checkMappings := func(want string) {
		t.Helper()
		var got string
		err := db.QueryRow(ctx, `SELECT string_agg(pair_id||':'||chrome_id,',' ORDER BY pair_id,chrome_id)
 FROM bookmark_sync_item WHERE user_id IN ($1,$2)`, owner, other).Scan(&got)
		if err != nil || got != want {
			t.Fatalf("mappings %q, want %q: %v", got, want, err)
		}
		if snap, err := tree.Snapshot(ctx, other); err != nil || !reflect.DeepEqual(peer, snap) {
			t.Fatal("other owner changed", snap, err)
		}
	}
	out := service.Move{BookmarkID: m.BookmarkID, SourcePath: &target, TargetPath: &root, Sort: 1}
	exec("UPDATE users SET version=2147483647 WHERE user_id=$1")
	before = read()
	if err := tree.Move(ctx, owner, out); err == nil || !strings.Contains(err.Error(), "22003") || !reflect.DeepEqual(read(), before) {
		t.Fatal("expected rollback after pruning", err)
	}
	checkMappings("inner:inside,outer:branch,outer:child,outer:sibling,peer:orphan")
	exec("UPDATE users SET version=1 WHERE user_id=$1")
	if err := tree.Move(ctx, owner, out); err != nil {
		t.Fatal(err)
	}
	checkMappings("inner:inside,outer:sibling,peer:orphan")
	back := read()
	if back.Version != 2 || back.Tree[""][0].ID != 90000001 || back.Tree[""][1].Sort != 3 || back.Tree[".90000001"][0].ID != 90000002 {
		t.Fatal(back)
	}
	if _, err := db.Exec(ctx, "DELETE FROM users WHERE user_id=$1", other); err != nil {
		t.Fatal(err)
	}
	if err := tree.Delete(ctx, owner, service.Deletion{PathList: []string{".90000001"}, BookmarkIDList: []int64{}}); err != nil {
		t.Fatal(err)
	}
	after := read()
	if after.Version != 3 || len(after.Tree) != 2 || after.Tree[target][0].ID != 90000003 || len(after.Tree[""]) != 1 {
		t.Fatal(after)
	}
	exec("DELETE FROM users WHERE user_id=$1")
	if nodes, err := tree.Tree(ctx, owner); err != nil || len(nodes) != 0 {
		t.Fatal("owner cleanup", tree, err)
	}
}
