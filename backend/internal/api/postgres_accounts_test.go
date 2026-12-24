package api_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FleyX/bookmark/internal/accounts/handler"
	"github.com/FleyX/bookmark/internal/accounts/remote"
	"github.com/FleyX/bookmark/internal/accounts/repository"
	accounts "github.com/FleyX/bookmark/internal/accounts/service"
	"github.com/FleyX/bookmark/internal/api"
	"github.com/FleyX/bookmark/internal/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type fakeGitHub struct{ profile string }

func (g *fakeGitHub) RoundTrip(r *http.Request) (*http.Response, error) {
	data := ""
	switch r.URL.String() {
	case "https://github.com/login/oauth/access_token":
		if r.Method != "POST" || r.FormValue("client_secret") != "fake" || r.FormValue("code") != "ok" {
			return nil, errors.New("unexpected authorization")
		}
		data = `{"access_token":"test-token"}`
		if g.profile == "" {
			data = "{}"
		}
	case "https://api.github.com/user":
		if r.Header.Get("Authorization") != "token test-token" {
			return nil, errors.New("missing token")
		}
		data = g.profile
	default:
		return nil, errors.New("unexpected network request")
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
}

// Called by backend/scripts/verify-go-postgres.sh against a fresh, disposable DB.
func TestPostgresAccounts(t *testing.T) {
	dsn, dir := os.Getenv("BOOKMARK_TEST_DB"), os.Getenv("BOOKMARK_TEST_STATE")
	if dsn == "" || dir == "" {
		t.Skip("run the isolated PostgreSQL matrix")
	}
	if !strings.HasPrefix(dsn, "postgres://postgres:local-only@127.0.0.1:") {
		t.Fatal("requires the matrix container")
	}
	ctx := t.Context()
	db, err := postgres.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	t.Run("initialized empty site", func(t *testing.T) { testInitializedEmptySite(t, db) })
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	save := func(name, token string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(token), 0600); err != nil {
			t.Fatal(err)
		}
	}
	github := &fakeGitHub{}
	messages := make(chan string, 1)
	s := testAccounts(db, accounts.Config{Host: "https://example.invalid/",
		GitHub: remote.GitHub{ClientID: "test", Secret: "fake", Transport: github}.Lookup,
		Mail: func(_ context.Context, to, subject, body string) error {
			if to != "owner@test.invalid" && to != "changed@test.invalid" {
				return errors.New("wrong recipient")
			}
			messages <- body
			return nil
		}})
	server := httptest.NewServer(api.API{Accounts: handler.Handler{Service: s}})
	defer server.Close()
	c := client{t, server.URL}
	c.call("POST", "/user/pluginSession", "", "", -1, "您尚未登录")
	login := func(name, password string) string {
		return fmt.Sprintf(`{"str":%q,"password":%q,"rememberMe":true}`, name, password)
	}
	admin := c.call("POST", "/user/login", login("admin", "Admin_123"), "", 1, "").(string)
	c.profile(admin, true, false)
	exec("UPDATE users SET is_admin=false WHERE username='admin'")
	c.call("GET", "/user/manage/page", "", admin, -3, "无权限访问")
	exec("UPDATE users SET is_admin=true WHERE username='admin'")

	// The password field here was read from the disposable 1.6.0 sample.
	exec(`INSERT INTO users(username,email,password,create_time,last_login_time) VALUES('owner','owner@test.invalid',$1,1700000000000,1700000000000)`, "3d76f26cb32c81acc7893c90811f58b7f67b6510")
	web := c.call("POST", "/user/login", login("OWNER", "Sample_123"), "", 1, "").(string)
	plugin := c.call("POST", "/user/pluginSession", "", web, 1, "").(string)
	save("reset", plugin)
	c.call("POST", "/baseInfo/email", `{"email":"changed@test.invalid","oldPassword":"bad"}`, web, 0, "密码校验失败，无法更新email")
	c.call("POST", "/baseInfo/email", `{"email":"admin@example.com","oldPassword":"Sample_123"}`, web, 0, "邮箱已经被注册")
	change := func() string {
		c.call("POST", "/baseInfo/email", `{"email":"changed@test.invalid","oldPassword":"Sample_123"}`, web, 1, "")
		_, key, ok := strings.Cut(<-messages, "https://example.invalid/public/verifyEmail?key=")
		if !ok || len(key) != 32 {
			t.Fatal("invalid verification URL")
		}
		return "/baseInfo/verifyEmail?secret=" + key
	}
	old := change()
	exec("UPDATE email_changes SET expires_at=now()")
	c.call("GET", old, "", "", 0, "验证链接已失效，请重新申请")
	old = change()
	exec("UPDATE users SET email='other@test.invalid' WHERE username='owner'")
	c.call("GET", old, "", "", 0, "验证链接已失效，请重新申请")
	exec("UPDATE users SET email='owner@test.invalid' WHERE username='owner'")
	old = change()
	link := change()
	c.call("GET", old, "", "", 0, "验证链接已失效，请重新申请")
	c.call("GET", link, "", "", 1, "")
	c.call("GET", link, "", "", 0, "验证链接已失效，请重新申请")
	if c.profile(web, false, false)["email"] != "changed@test.invalid" {
		t.Fatal("email change not applied")
	}

	send := func() string {
		c.call("GET", "/user/authCode?email=changed@test.invalid", "", "", 1, "")
		return (<-messages)[:6]
	}
	code := send()
	exec("UPDATE reset_codes SET expires_at=now()")
	reset := func(code string) error { return s.ResetPassword(ctx, "changed@test.invalid", "Reset_123", code) }
	if err := reset(code); err == nil || err.Error() != "验证码错误" {
		t.Fatal("expired code accepted")
	}
	for _, identifier := range []string{"owner", "changed@test.invalid"} {
		for range 5 {
			c.call("POST", "/user/login", login(identifier, "bad"), "", -2, "账号密码错误")
		}
	}
	exec("UPDATE login_failures SET expires_at=now() WHERE identifier='owner'")
	c.call("POST", "/user/login", login("owner", "Sample_123"), "", 1, "")
	code = send()
	if err := reset("wrong"); err == nil || err.Error() != "验证码错误" {
		t.Fatal("wrong code accepted")
	}
	results := make(chan error, 2)
	for range 2 {
		go func() { results <- reset(code) }()
	}
	a, b := <-results, <-results
	if (a == nil) == (b == nil) || errors.Join(a, b).Error() != "验证码错误" {
		t.Fatalf("single-use reset: %v, %v", a, b)
	}
	c.status(web, false)
	c.status(plugin, false)
	afterReset := c.call("POST", "/user/login", login("changed@test.invalid", "Reset_123"), "", 1, "").(string)
	c.call("POST", "/user/login", login("owner", "Reset_123"), "", 1, "")
	body := fmt.Sprintf(`{"email":"changed@test.invalid","authCode":%q,"password":"Again_123"}`, send())
	c.call("POST", "/user/resetPassword", body, "", 1, "")
	c.call("POST", "/user/resetPassword", body, "", -2, "验证码错误")
	c.status(afterReset, false)
	valid := c.call("POST", "/user/login", login("changed@test.invalid", "Again_123"), "", 1, "").(string)
	save("valid", valid)
	c.status(valid+"tampered", false)
	c.call("POST", "/user/resetPassword", `{"password":"Valid123","email":"missing@test.invalid","authCode":"000000"}`, "", -2, "用户不存在")
	revoked := c.call("POST", "/user/login", login("owner", "Again_123"), "", 1, "").(string)
	save("revoked", revoked)
	c.call("POST", "/user/logout", "", revoked, 1, "")
	c.status(revoked, false)
	c.status(valid, true)

	oauth := func(code int, msg string) any {
		return c.call("POST", "/user/oAuthLogin", `{"type":"github","code":"ok"}`, "", code, msg)
	}
	oauth(0, "github登陆失败，请稍后重试")
	github.profile = `{"id":100,"email":null}`
	oauth(-2, "首次 GitHub 登录需要公开邮箱，长度不超过40位")
	github.profile = `{"id":100,"email":"github@test.invalid","login":"admin"}`
	gh := oauth(1, "").(string)
	profile := c.profile(gh, false, true)
	if profile["username"] == "admin" || profile["githubId"] != "100" {
		t.Fatal("OAuth identity")
	}
	c.call("POST", "/baseInfo/password", `{"password":"First123"}`, gh, 1, "")
	c.profile(gh, false, false)
	github.profile = `{"id":100,"email":null}`
	if c.profile(oauth(1, "").(string), false, false)["email"] != "github@test.invalid" {
		t.Fatal("local email overwritten")
	}
	exec("UPDATE users SET status=0 WHERE github_id=100")
	c.status(gh, false)
	save("disabled", gh)
	oauth(-2, "账号已被禁用，请联系管理员")
	c.call("POST", "/user/login", login("github@test.invalid", "First123"), "", -2, "账号已被禁用，请联系管理员")
	github.profile = `{"id":101,"email":"github@test.invalid"}`
	oauth(-2, "该邮箱已绑定其他 GitHub 账号")
	github.profile = `{"id":102,"email":"changed@test.invalid"}`
	if c.profile(oauth(1, "").(string), false, false)["username"] != "owner" {
		t.Fatal("email binding")
	}
	github.profile = `{"id":103,"email":"temp@test.invalid","login":"temp"}`
	deleted := oauth(1, "").(string)
	exec("DELETE FROM users WHERE github_id=103")
	c.status(deleted, false)
	save("deleted", deleted)
	c.call("GET", "/home/pin", "", deleted, 1, "")
	exec("UPDATE sessions SET expires_at=now() WHERE user_id=(SELECT user_id FROM users WHERE username='admin')")
	c.status(admin, false)
}

func testAccounts(db *pgxpool.Pool, config accounts.Config) *accounts.Service {
	bind := func(tx pgx.Tx) accounts.Tx {
		return accounts.Tx{Accounts: repository.New(tx), InitializePreferences: func(ctx context.Context, id int64) error {
			return initializePreferences(ctx, tx, id)
		}}
	}
	transactions := accounts.Transactions{
		Write:         postgres.NewTransaction(db, bind),
		ReadSnapshot:  postgres.NewTransactionWithOptions(db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, bind),
		ReadCommitted: postgres.NewTransactionWithOptions(db, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, bind),
	}

	config.Secret = []byte(os.Getenv("JWT_SECRET"))
	return accounts.New(repository.New(db), transactions, config)
}

// Shadow site tables on a single connection so this case cannot change
// the accounts and sessions used by the live HTTP and restart checks.
func testInitializedEmptySite(t *testing.T, db *pgxpool.Pool) {
	ctx := t.Context()
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `CREATE TEMP TABLE site_state AS SELECT true AS singleton,true AS accounts_initialized;
 CREATE TEMP TABLE users (user_id bigint)`); err != nil {
		t.Fatal(err)
	}
	s := accounts.New(nil, accounts.Transactions{Write: func(_ context.Context, work func(accounts.Tx) error) error {
		return work(accounts.Tx{Accounts: repository.New(tx)})
	}}, accounts.Config{Secret: []byte("test")})
	if err := s.Initialize(ctx, ""); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM users").Scan(&count); err != nil || count != 0 {
		t.Fatalf("initialized site created administrator: count=%d err=%v", count, err)
	}
}
