package wiring

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/FleyX/bookmark/internal/apperr"
	"github.com/FleyX/bookmark/internal/postgres"
	"github.com/FleyX/bookmark/internal/sync/domain"
	"github.com/FleyX/bookmark/internal/sync/service"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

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

// Run full use cases inside a disposable transaction so the icon worker
// cannot claim any of these rows between assertions.
func isolatedSync(tx pgx.Tx) *service.Service {
	return service.New(func(_ context.Context, work func(service.Transaction) error) error { return work(bind(tx)) })
}

func TestPairingIconQueue(t *testing.T) {
	ctx := t.Context()
	tx, err := pairingDB(t).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)

	var owner, root int64
	if err := tx.QueryRow(ctx, `INSERT INTO users(username,email,create_time,last_login_time)
 VALUES('pairicons','pairicons@test.invalid',0,0) RETURNING user_id`).Scan(&owner); err != nil {
		t.Fatal(err)
	}

	if err = tx.QueryRow(ctx, `INSERT INTO bookmark(user_id,path,type,name,url,sort,search_key,add_time,create_time)
 VALUES($1,'',1,'根','',1,'',0,0) RETURNING bookmark_id`, owner).Scan(&root); err != nil {
		t.Fatal(err)
	}
	s := isolatedSync(tx)
	title, url := "同步链接", "https://example.invalid/"
	in := service.Input{PairID: "icons", ProfileUUID: "profile", ChromeRootID: "root", AppRootBookmarkID: &root, ChromeTree: []*service.ChromeNode{{ID: "link", Title: &title, URL: &url}}}
	result, err := s.Sync(ctx, owner, "merge", &in)
	if err != nil {
		t.Fatal(err)
	}
	tree := result.(service.MergeResult).Tree
	n := tree[0]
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

	in.Tree = []*service.SubmittedNode{{AppID: n.AppID, Title: &title, URL: &url}}
	in.Revision = domain.Revision(tree, true)
	in.OperationID = "edit"
	title = "保留图标"
	result, err = s.Sync(ctx, owner, "apply", &in)
	if err != nil {
		t.Fatal(err)
	}
	check(saved, false)
	in.Revision = result.(service.Operation).Revision
	in.OperationID = "replace"
	url = "https://EXAMPLE.invalid"
	if _, err = s.Sync(ctx, owner, "apply", &in); err != nil {
		t.Fatal(err)
	}
	check("", true)
}

func TestPairingRollback(t *testing.T) {
	ctx := t.Context()
	db := pairingDB(t)
	s := Sync(db)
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
	before, err := Bookmarks(db).Snapshot(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	title, parent := "根", "0"
	in := service.Input{PairID: "50000000-0000-4000-9000-000000000000", ProfileUUID: "10000000-0000-4000-9000-000000000000", ChromeRootID: "1", AppRootBookmarkID: &root,
		ChromeTree: []*service.ChromeNode{{ID: "2", Title: &title}}, ChromeRootTitle: &title, ChromeRootParentID: &parent, Direction: domain.KeepBrowser, OperationID: "20000000-0000-4000-9000-000000000000"}
	p, err := s.Sync(ctx, owner, "overwrite/preview", &in)
	if err != nil {
		t.Fatal(err)
	}
	in.Fingerprint = p.(*service.Preview).Fingerprint
	for _, action := range []string{"merge", "overwrite/confirm"} {
		if _, err := s.Sync(ctx, owner, action, &in); err == nil || !strings.Contains(err.Error(), "22003") {
			t.Fatalf("expected version overflow, got %v", err)
		}
		after, err := Bookmarks(db).Snapshot(ctx, owner)
		if err != nil || !reflect.DeepEqual(before, after) {
			t.Fatalf("partial tree after %s: %v", action, err)
		}
		if _, err = s.Sync(ctx, owner, "state", &in); err != apperr.Rule("同步目录对不存在") {
			t.Fatalf("pair survived %s: %v", action, err)
		}
	}

	// A V33 receipt is independent from the live tree. Import one directly
	// and make the next apply fail after saving its replacement.
	in.ChromeTree = []*service.ChromeNode{}
	if _, err := s.Sync(ctx, owner, "merge", &in); err != nil {
		t.Fatal(err)
	}
	const legacy = `{"operationId":"20000000-0000-4000-9000-000000000000","revision":"9d0225662ca70c81f39f09af9fa361de00c8db94c2814752e8681b1232ed8ff1","tree":[{"appId":21,"chromeId":"2","title":"空🌿","url":null,"children":[]},{"appId":22,"chromeId":"3","title":"云端","url":"https://test.invalid","children":null}],"acceptedAt":"1780000000123"}`
	if _, err = db.Exec(ctx, `UPDATE bookmark_sync_pair SET last_operation_id=$2,last_operation_accepted_at=1780000000123,last_operation_result=$3 WHERE pair_id=$1`, in.PairID, in.OperationID, legacy); err != nil {
		t.Fatal(err)
	}
	in.Tree = []*service.SubmittedNode{{Title: &title, ChromeID: &parent}}
	in.Revision = "obsolete"
	replay, err := s.Sync(ctx, owner, "apply", &in)
	if err != nil {
		t.Fatal(err)
	}
	var accepted domain.AcceptedOperation
	if err = json.Unmarshal([]byte(legacy), &accepted); err != nil || !reflect.DeepEqual(replay, service.Operation{OperationID: accepted.OperationID, Revision: accepted.Revision, Tree: accepted.Tree, Replayed: true}) {
		t.Fatalf("legacy replay: %v %v", replay, err)
	}
	in.Revision = domain.Revision([]*service.Node{}, true)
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
	if _, err = s.Sync(ctx, owner, "apply", &in); err != apperr.Rule("应用书签不在当前同步目录内："+strconv.FormatInt(outside, 10)) {
		t.Fatalf("moved mapping: %v", err)
	}
	in.OperationID = accepted.OperationID
	state, err := s.Sync(ctx, owner, "state", &in)
	if err != nil {
		t.Fatal(err)
	}
	live := state.(service.State)
	if !reflect.DeepEqual(live.Accepted, &accepted) || live.Revision != in.Revision || len(live.Tree) != 0 {
		t.Fatalf("partial apply: %+v", state)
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

	var owner int64
	if err := tx.QueryRow(ctx, `INSERT INTO users(username,email,create_time,last_login_time)
 VALUES ('scope','scope@test.invalid',0,0) RETURNING user_id`).Scan(&owner); err != nil {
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
		if _, err := tx.Exec(ctx, query, owner); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tx.Exec(ctx, "SET LOCAL plan_cache_mode=force_generic_plan"); err != nil {
		t.Fatal(err)
	}

	s := isolatedSync(tx)
	root := int64(71)
	title := "child"
	in := service.Input{PairID: "current", ProfileUUID: "profile", ChromeRootID: "root", AppRootBookmarkID: &root, ChromeTree: []*service.ChromeNode{{ID: "taken", Title: &title}}}
	if _, err = s.Sync(ctx, owner, "merge", &in); err != domain.Overlap {
		t.Fatalf("accepted a peer binding: %v", err)
	}
	in.ProfileUUID = "different"
	result, err := s.Sync(ctx, owner, "merge", &in)
	if err != nil {
		t.Fatal(err)
	}
	tree := result.(service.MergeResult).Tree
	if len(tree) != 1 || *tree[0].AppID != 72 || len(tree[0].Children) != 1 || *tree[0].Children[0].AppID != 73 {
		t.Fatalf("scope %v", tree)
	}
}

// Reject actual SQL writes independently. The replacement deletes the old
// bookmark (cascading its mapping) and inserts a new one before either fault.
func TestPairingStorageFailures(t *testing.T) {
	ctx := t.Context()
	db := pairingDB(t)
	var owner, root int64
	if err := db.QueryRow(ctx, `INSERT INTO users(username,email,create_time,last_login_time)
 VALUES('syncfault','syncfault@test.invalid',0,0) RETURNING user_id`).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `INSERT INTO bookmark(user_id,path,type,name,url,sort,search_key,add_time,create_time)
 VALUES($1,'',1,'根','',1,'',0,0) RETURNING bookmark_id`, owner).Scan(&root); err != nil {
		t.Fatal(err)
	}
	s := Sync(db)
	in := service.Input{PairID: "fault", ProfileUUID: "profile", ChromeRootID: "root", AppRootBookmarkID: &root, ChromeTree: []*service.ChromeNode{}}
	if _, err := s.Sync(ctx, owner, "merge", &in); err != nil {
		t.Fatal(err)
	}
	old := "old"
	in.Tree = []*service.SubmittedNode{{Title: &old, ChromeID: &old}}
	in.OperationID = "accepted"
	in.Revision = domain.Revision([]*domain.SyncNode{}, true)
	result, err := s.Sync(ctx, owner, "apply", &in)
	if err != nil {
		t.Fatal(err)
	}
	next := "replacement"
	in.Tree = []*service.SubmittedNode{{Title: &next, ChromeID: &next}}
	in.OperationID = "retry"
	in.Revision = result.(service.Operation).Revision
	read := func() string {
		t.Helper()
		var snapshot string
		err := db.QueryRow(ctx, `SELECT jsonb_build_array(version,
 (SELECT jsonb_agg(b ORDER BY bookmark_id) FROM bookmark b WHERE user_id=$1),
 (SELECT jsonb_agg(i ORDER BY app_bookmark_id) FROM bookmark_sync_item i WHERE user_id=$1),
 (SELECT jsonb_agg(p ORDER BY pair_id) FROM bookmark_sync_pair p WHERE user_id=$1))::text
 FROM users WHERE user_id=$1`, owner).Scan(&snapshot)
		if err != nil {
			t.Fatal(err)
		}
		return snapshot
	}
	before := read()
	for _, fault := range []struct{ table, check string }{
		{"bookmark_sync_item", "chrome_id <> 'replacement'"},
		{"bookmark_sync_pair", "last_operation_id <> 'retry'"},
	} {
		t.Run(fault.table, func(t *testing.T) {
			alter := "ALTER TABLE " + fault.table
			if _, err := db.Exec(ctx, alter+" ADD CONSTRAINT sync_fault CHECK ("+fault.check+")"); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if _, err := db.Exec(ctx, alter+" DROP CONSTRAINT sync_fault"); err != nil {
					t.Fatal(err)
				}
			}()
			if _, err := s.Sync(ctx, owner, "apply", &in); err == nil || !strings.Contains(err.Error(), "sync_fault") {
				t.Fatalf("expected storage failure: %v", err)
			}
			if got := read(); got != before {
				t.Fatalf("partial commit: %s", got)
			}
		})
	}
	if _, err := s.Sync(ctx, owner, "apply", &in); err != nil || read() == before {
		t.Fatalf("retry: %v", err)
	}
}
