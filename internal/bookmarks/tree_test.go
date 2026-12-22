package bookmarks

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/FleyX/bookmark/internal/postgres"
)

// Run only on the disposable matrix in scripts/verify-bookmark-tree.sh.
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
	service := Service{DB: db}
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
	read := func() Snapshot {
		t.Helper()
		snap, err := service.Snapshot(ctx, owner)
		if err != nil {
			t.Fatal(err)
		}
		return snap
	}
	root, target := "", ".900000010"
	m := Move{BookmarkID: 90000001, SourcePath: &root, TargetPath: &target, Sort: 1}
	before := read()
	if err := service.Move(ctx, owner, m); err == nil || !reflect.DeepEqual(read(), before) {
		t.Fatal("failed move was partially committed")
	}
	exec("UPDATE users SET version=0 WHERE user_id=$1")
	if err := service.Move(ctx, owner, m); err != nil {
		t.Fatal(err)
	}
	moved := read()
	if moved.Version != 1 || moved.Tree[target][1].ID != 90000003 || moved.Tree[target+".90000001"][0].ID != 90000002 {
		t.Fatal(moved)
	}
	if err := service.Move(ctx, owner, Move{BookmarkID: m.BookmarkID, SourcePath: &target, TargetPath: &root, Sort: -1}); err != nil {
		t.Fatal(err)
	}
	if err := service.Delete(ctx, owner, Deletion{PathList: []string{".90000001"}, BookmarkIDList: []int64{}}); err != nil {
		t.Fatal(err)
	}
	after := read()
	if after.Version != 3 || len(after.Tree) != 2 || after.Tree[target][0].ID != 90000003 || len(after.Tree[""]) != 1 {
		t.Fatal(after)
	}
	exec("DELETE FROM users WHERE user_id=$1")
	if tree, err := service.Tree(ctx, owner); err != nil || len(tree) != 0 {
		t.Fatal("owner cleanup", tree, err)
	}
}
