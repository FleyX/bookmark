package api_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/FleyX/bookmark/cmd/bookmark/wiring"
	"github.com/FleyX/bookmark/internal/accounts/handler"
	accounts "github.com/FleyX/bookmark/internal/accounts/service"
	"github.com/FleyX/bookmark/internal/api"
	"github.com/FleyX/bookmark/internal/apperr"
	"github.com/FleyX/bookmark/internal/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Run on the disposable site created by verify-go-postgres.sh. Synthetic IDs
// keep the damaged fixtures independent of the sequence used by live tests.
func TestManagementStorage(t *testing.T) {
	dsn := os.Getenv("BOOKMARK_TEST_MANAGE_DB")
	if dsn == "" {
		t.Skip("run backend/scripts/verify-go-postgres.sh")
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
	exec := func(q string) {
		t.Helper()
		if _, err := db.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	check := func(q string, want int) {
		t.Helper()
		var got int
		if err := db.QueryRow(ctx, q).Scan(&got); err != nil || got != want {
			t.Fatalf("%s got %d want %d: %v", q, got, want, err)
		}
	}
	s := testAccounts(db, accounts.Config{})
	files, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer files.Close()
	server := httptest.NewServer(api.API{
		Accounts:  handler.Handler{Service: s, Files: files},
		Bookmarks: wiring.Bookmarks(db),
	})
	defer server.Close()
	c := client{t, server.URL}
	admin := c.call("POST", "/user/login", `{"str":"admin","password":"Admin_123"}`, "", 1, "").(string)

	exec(`INSERT INTO users(user_id,username,email,create_time,last_login_time,status,is_admin)
 VALUES(901,'fixture','a@test.invalid',0,0,1,false),(902,'disabled','b@test.invalid',0,0,0,true);
 INSERT INTO bookmark(bookmark_id,user_id,path,type,name,url,sort,search_key,add_time,create_time)
 VALUES(101,901,'',1,'中国','',1,'old',0,0),(102,901,'.101',0,'中国','about:blank',1,'old',0,0),
 (103,901,'.missing',1,'x','',0,'',0,0),(104,901,'.missing.103',0,'x','',0,'',0,0),
 (105,901,'.101.102',0,'x','',0,'',0,0),(106,901,'.101.102',0,'x','',0,'',0,0),
 (107,901,'.999',0,'repair','',0,'',0,0),(108,902,'.101',0,'foreign','',0,'',0,0),
 (109,902,'',1,'中国','',1,'old',0,0),(110,902,'.109',0,'中国','',1,'old',0,0);
 INSERT INTO pin_bookmark(user_id,bookmark_id,sort,create_date) VALUES(901,102,1,0),(901,104,2,0),(902,110,1,0);
 INSERT INTO bookmark_sync_pair(pair_id,user_id,profile_uuid,chrome_root_id,app_root_bookmark_id,create_time,update_time)
 VALUES('ok',901,'a','1',101,0,0),('bad',901,'a','2',103,0,0),('other',902,'b','1',109,0,0);
 INSERT INTO bookmark_sync_item VALUES(901,'ok',102,'1',0),(901,'bad',104,'2',0),(902,'other',110,'3',0);
 CREATE FUNCTION reject_mutation() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected'; END $$;`)
	if err := s.ResetUserPassword(ctx, 901, "Fixture_09"); err != nil {
		t.Fatal(err)
	}
	web := c.call("POST", "/user/login", `{"str":"fixture","password":"Fixture_09"}`, "", 1, "").(string)
	const personal = "/bookmark/dealBadBookmark"
	const global = "/user/dealAllUserBookmark"
	inspect := func(route, token, body string, want any) {
		t.Helper()
		got := c.call("POST", route, body, token, 1, "")
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("unexpected paths %v", got)
		}
	}
	bad := []any{".101.102", ".999", ".missing", ".missing.103"}
	for _, body := range []string{`{"delete":false,"userId":902}`, `{"delete":null}`, `{"delete":"1"}`, `{"delete":1.5}`} {
		inspect(personal, web, body, bad)
	}
	c.call("POST", personal, "{}", web, 0, "服务器异常")
	inspect(global, admin, `{"delete":false}`, map[string]any{"901": bad, "902": []any{".101"}})
	check("SELECT sum(version) FROM users WHERE user_id IN (901,902)", 0)
	exec(`UPDATE bookmark SET path='.101' WHERE bookmark_id=107;
 CREATE TRIGGER fail_second BEFORE DELETE ON bookmark FOR EACH ROW WHEN (OLD.user_id=902) EXECUTE FUNCTION reject_mutation()`)
	c.call("POST", global, `{"delete":true}`, admin, 0, "服务器异常")
	check("SELECT count(*) FROM bookmark WHERE user_id IN (901,902)", 10)
	check("SELECT sum(version) FROM users WHERE user_id IN (901,902)", 0)
	check("SELECT count(*) FROM bookmark_sync_item WHERE user_id=901", 2)
	exec("DROP TRIGGER fail_second ON bookmark")
	inspect(personal, web, `{"delete":1,"userId":902}`, []any{".101.102", ".missing", ".missing.103"})
	inspect(global, admin, `{"delete":true}`, map[string]any{"902": []any{".101"}})
	inspect(global, admin, `{"delete":true}`, map[string]any{})
	check("SELECT count(*) FROM users WHERE user_id IN (901,902) AND version=1", 2)
	check("SELECT count(*) FROM bookmark WHERE bookmark_id=107", 1)
	check("SELECT count(*) FROM pin_bookmark WHERE user_id=901", 1)
	check("SELECT count(*) FROM bookmark_sync_pair WHERE user_id=901", 1)
	exec(`INSERT INTO bookmark(bookmark_id,user_id,path,type,name,url,sort,search_key,add_time,create_time)
 SELECT n+10000,901,'',1,'中国','',n,'stale',0,0 FROM generate_series(1,1101) n;
 CREATE TRIGGER fail_rebuild BEFORE UPDATE ON bookmark FOR EACH ROW WHEN (OLD.bookmark_id=11101) EXECUTE FUNCTION reject_mutation()`)
	c.call("POST", "/bookmark/allPinyinCreate", "{}", admin, 0, "服务器异常")
	check("SELECT count(*) FROM bookmark WHERE user_id=901 AND search_key='stale'", 1101)
	check("SELECT count(*) FROM users WHERE user_id IN (901,902) AND version=1", 2)
	exec("DROP TRIGGER fail_rebuild ON bookmark")
	c.call("POST", "/bookmark/allPinyinCreate", "{}", admin, 1, "")
	check("SELECT count(*) FROM users WHERE user_id IN (901,902) AND version=2", 2)
	check("SELECT count(*) FROM bookmark WHERE user_id IN (901,902) AND name='中国' AND search_key NOT LIKE '中国||zhongguo||zg%'", 0)

	exec(`INSERT INTO search_engine(user_id,checked,name,url,icon) VALUES(901,true,'test','','');
 INSERT INTO notify_announce(sender_id,title,created_date,start_date,end_date) VALUES(1,'notice',0,0,1);
 INSERT INTO user_notify_announce(user_id,notify_announce_id) SELECT 901,notify_announce_id FROM notify_announce;
 INSERT INTO feedback(user_id,type,content) VALUES(901,'bug','preserved'),(902,'advice','other');
 INSERT INTO login_failures VALUES('fixture',1,now()+interval '1 day');
 INSERT INTO reset_codes VALUES(901,'a@test.invalid','code',now()+interval '1 day');
 INSERT INTO password_checks VALUES('action',901,now()+interval '1 day');
 INSERT INTO email_changes VALUES(901,'secret','a@test.invalid','c@test.invalid',now()+interval '1 day');
 CREATE TRIGGER fail_detach BEFORE UPDATE ON feedback FOR EACH ROW EXECUTE FUNCTION reject_mutation()`)
	// Revocation is part of disabling the account. A failed revocation must
	// leave both the previous status and the issued session intact.
	exec(`CREATE TRIGGER fail_revocation BEFORE DELETE ON sessions FOR EACH ROW
 WHEN (OLD.user_id=901) EXECUTE FUNCTION reject_mutation()`)
	c.call("POST", "/user/manage/status", `{"userId":901,"status":0}`, admin, 0, "服务器异常")
	c.status(web, true)
	check("SELECT status FROM users WHERE user_id=901", 1)
	exec("DROP TRIGGER fail_revocation ON sessions")

	// Fail after the account and its first preference have been inserted.
	exec(`CREATE TRIGGER fail_defaults BEFORE INSERT ON search_engine FOR EACH ROW
 WHEN (NEW.checked=false) EXECUTE FUNCTION reject_mutation()`)
	c.call("PUT", "/user", `{"username":"Rollback03","email":"rollback03@test.invalid","password":"Pass_123"}`, "", 0, "服务器异常")
	check("SELECT count(*) FROM users WHERE username='Rollback03'", 0)
	check("SELECT count(*) FROM search_engine e LEFT JOIN users u USING(user_id) WHERE u.user_id IS NULL", 0)
	exec("DROP TRIGGER fail_defaults ON search_engine")
	for range 2 {
		if _, err := s.UpdateIcon(ctx, files, 901, "test.png", strings.NewReader("fixture")); err != nil {
			t.Fatal(err)
		}
	}
	if err := files.WriteFile("icon/902.123.png", []byte("other"), 0600); err != nil {
		t.Fatal(err)
	}
	const remove = "/user/manage?userId=901"
	c.call("DELETE", remove, "", admin, 0, "服务器异常")
	c.status(web, true)
	check("SELECT count(*) FROM login_failures WHERE identifier='fixture'", 1)
	for _, table := range []string{"users", "search_engine", "reset_codes", "password_checks", "email_changes", "feedback", "user_notify_announce", "pin_bookmark", "bookmark_sync_pair"} {
		check("SELECT count(*) FROM "+table+" WHERE user_id=901", 1)
	}
	check("SELECT count(*) FROM bookmark WHERE user_id=901", 1104)
	check("SELECT count(*) FROM feedback WHERE user_id=902", 1)
	check("SELECT count(*) FROM bookmark_sync_item WHERE user_id=901", 1)
	avatars := func(want int) {
		t.Helper()
		dir, err := files.Open("icon")
		if err != nil {
			t.Fatal(err)
		}
		defer dir.Close()
		items, err := dir.ReadDir(-1)
		if err != nil || len(items) != want {
			t.Fatal("avatar count", len(items), err)
		}
	}
	avatars(3)
	check("SELECT count(*) FROM pending_avatar_cleanup", 0)
	exec("DROP TRIGGER fail_detach ON feedback; DROP FUNCTION reject_mutation()")
	c.call("DELETE", remove, "", admin, 1, "")
	c.status(web, false)
	avatars(1)
	check("SELECT count(*) FROM pending_avatar_cleanup", 0)
	// Simulate a crash after commit but before the files could be removed.
	if err := files.WriteFile("icon/901.456.png", []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	exec("INSERT INTO pending_avatar_cleanup VALUES(901)")
	if err := files.Rename("icon", "stored"); err != nil {
		t.Fatal(err)
	}
	if err := files.WriteFile("icon", []byte("blocked"), 0600); err != nil {
		t.Fatal(err)
	}
	s.CleanupAvatars(ctx, files)
	check("SELECT count(*) FROM pending_avatar_cleanup", 1)
	if err := files.Remove("icon"); err != nil {
		t.Fatal(err)
	}
	if err := files.Rename("stored", "icon"); err != nil {
		t.Fatal(err)
	}
	s.CleanupAvatars(ctx, files)
	avatars(1)
	check("SELECT count(*) FROM pending_avatar_cleanup", 0)
	if _, err := files.Stat("icon/902.123.png"); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"users", "sessions", "search_engine", "reset_codes", "password_checks", "email_changes", "feedback", "user_notify_announce", "bookmark", "pin_bookmark", "bookmark_sync_item", "bookmark_sync_pair"} {
		check("SELECT count(*) FROM "+table+" WHERE user_id=901", 0)
	}
	check("SELECT count(*) FROM login_failures WHERE identifier='fixture'", 0)
	check("SELECT count(*) FROM feedback WHERE user_id IS NULL AND content='preserved'", 1)
	for _, table := range []string{"users", "feedback", "pin_bookmark", "bookmark_sync_item", "bookmark_sync_pair"} {
		check("SELECT count(*) FROM "+table+" WHERE user_id=902", 1)
	}
	check("SELECT count(*) FROM bookmark WHERE user_id=902", 2)
	// User 902 remains a disabled admin throughout both races.
	for _, isolation := range []pgx.TxIsoLevel{pgx.ReadCommitted, pgx.RepeatableRead} {
		exec(`INSERT INTO users(user_id,username,email,password,create_time,last_login_time,is_admin)
 SELECT id,name,name||'@test.invalid',password,0,0,true FROM users
 CROSS JOIN (VALUES(903,'third'),(904,'fourth')) AS fixture(id,name) WHERE user_id=1`)
		t.Run(string(isolation), func(t *testing.T) {
			testLastAdmin(t, db, isolation)
		})
		exec(`UPDATE users SET is_admin=true WHERE user_id=1;
 DELETE FROM users WHERE user_id IN(903,904); DELETE FROM pending_avatar_cleanup WHERE user_id=904`)
	}

	exec("CREATE TABLE saved_state AS TABLE site_state; DELETE FROM site_state")
	err = s.SetStatus(ctx, 902, 1)
	exec("INSERT INTO site_state TABLE saved_state; DROP TABLE saved_state")
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("missing site lock row: %v", err)
	}
	check("SELECT count(*) FROM users WHERE user_id=902 AND status=0 AND is_admin", 1)
	exec("DELETE FROM users WHERE user_id=902")
}

func testLastAdmin(t *testing.T, site *pgxpool.Pool, isolation pgx.TxIsoLevel) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cfg := site.Config()
	cfg.ConnConfig.RuntimeParams["default_transaction_isolation"] = string(isolation)
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := testAccounts(db, accounts.Config{})
	var level string
	if err := db.QueryRow(ctx, "SHOW transaction_isolation").Scan(&level); err != nil || level != string(isolation) {
		t.Fatalf("default isolation %q: %v", level, err)
	}

	// Hold the singleton until all three writers have taken their initial
	// snapshots. A repeatable-read writer would keep that snapshot after waiting.
	gate, err := site.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer gate.Rollback(ctx)
	if _, err := gate.Exec(ctx, "SELECT FROM site_state WHERE singleton FOR UPDATE"); err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 3)
	go func() { results <- s.SetAdmin(ctx, 1, false) }()
	go func() { results <- s.SetStatus(ctx, 903, 0) }()
	go func() { results <- s.DeleteUser(ctx, 904) }()
	for {
		var waiting int
		if err := gate.QueryRow(ctx, `SELECT count(*) FROM pg_locks WHERE relation='site_state'::regclass
 AND mode='RowShareLock' AND granted AND pid<>pg_backend_pid()`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting == 3 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := gate.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	blocked := 0
	for range 3 {
		if err := <-results; err != nil {
			if kind, message := apperr.Classify(err); kind != apperr.Business || message != "系统至少需要保留一个可登录的管理员" {
				t.Fatal(err)
			}
			blocked++
		}
	}
	var enabled int
	var name string
	if err := db.QueryRow(ctx, "SELECT count(*),coalesce(min(username),'') FROM users WHERE is_admin AND status=1").Scan(&enabled, &name); err != nil {
		t.Fatal(err)
	}
	if blocked != 1 || enabled != 1 {
		t.Fatalf("last admin protection: blocked=%d enabled=%d", blocked, enabled)
	}
	token, err := s.Login(ctx, name, "Admin_123", false)
	if err != nil {
		t.Fatal(err)
	}
	if u, err := s.Authenticate(ctx, token); err != nil || u == nil || !u.Admin {
		t.Fatalf("surviving admin %q: %v", name, err)
	}
}
