package api_test

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FleyX/bookmark/internal/accounts/handler"
	accounts "github.com/FleyX/bookmark/internal/accounts/service"
	"github.com/FleyX/bookmark/internal/api"
)

func TestManagementValidation(t *testing.T) {
	server := httptest.NewServer(api.API{Accounts: handler.Handler{Service: accounts.New(nil, accounts.Transactions{}, accounts.Config{})}, Authenticate: func(context.Context, string) (*api.User, error) {
		return &api.User{ID: 1, Admin: true}, nil
	}})
	defer server.Close()
	c := client{t, server.URL}
	for _, tc := range []struct{ route, body, message string }{
		{"/admin", `{"isAdmin":true}`, "用户id不能为空"},
		{"/admin", `{"userId":1,"isAdmin":null}`, "管理员身份不能为空"},
		{"/status", `{"userId":1}`, "用户状态不能为空"},
		{"/status", `{"userId":1,"status":2}`, "用户状态非法"},
		{"/resetPassword", `{"userId":1}`, "密码不能为空"},
		{"/resetPassword", `{"userId":1,"password":"bad"}`, "密码为6-18位数字、字母或下划线"},
		{"", `{"userId":1,"username":" "}`, "用户名不能为空"},
		{"", `{"userId":1,"username":"abc"}`, "邮箱不能为空"},
		{"", `{"userId":1,"username":"abc","email":"` + strings.Repeat("😀", 17) + `@example.com"}`, "邮箱最多40个字符"},
	} {
		c.call("POST", "/user/manage"+tc.route, tc.body, "admin", -2, tc.message)
	}
	c.call("PUT", "/user/manage", `{"username":"abc","email":"a@test.invalid","password":"bad"}`, "admin", -2, "密码为6-18位组合")
	c.call("POST", "/user/dealAllUserBookmark", "{}", "admin", 0, "服务器异常")
}

// Run the same requests on a disposable 1.6.0 server or the Go matrix.
// Requires one enabled administrator, no damaged paths and no user named Ops09.
func TestLiveManagement(t *testing.T) {
	origin := os.Getenv("BOOKMARK_TEST_MANAGEMENT")
	if origin == "" {
		t.Skip("需要隔离管理站点")
	}
	if !strings.HasPrefix(origin, "http://127.0.0.1:") {
		t.Fatal("requires isolated loopback site")
	}
	c := client{t, origin}
	login := func(name, password string) string {
		t.Helper()
		return c.call("POST", "/user/login", fmt.Sprintf(`{"str":%q,"password":%q}`, name, password), "", 1, "").(string)
	}
	admin := login("admin", os.Getenv("INITIAL_ADMIN_PASSWORD"))
	adminID := int(c.profile(admin, true, false)["userId"].(float64))
	const manage = "/user/manage"
	const last = "系统至少需要保留一个可登录的管理员"
	c.call("POST", manage+"/admin", fmt.Sprintf(`{"userId":%d,"isAdmin":false}`, adminID), admin, 0, last)
	c.call("POST", manage+"/status", fmt.Sprintf(`{"userId":%d,"status":0}`, adminID), admin, 0, last)
	c.call("DELETE", fmt.Sprintf("%s?userId=%d", manage, adminID), "", admin, 0, last)
	c.call("POST", manage+"/status", `{"userId":1,"status":3}`, admin, -2, "用户状态非法")
	c.call("POST", manage+"/admin", `{"userId":1}`, admin, -2, "管理员身份不能为空")
	c.call("POST", manage+"/resetPassword", `{"userId":1,"password":"!"}`, admin, -2, "密码为6-18位数字、字母或下划线")
	c.call("GET", manage+"/page", "", admin, 0, "服务器异常")
	emptyPage := c.call("GET", manage+"/page?pageNum=1&pageSize=50&keyword=%25", "", admin, 1, "").(map[string]any)
	if emptyPage["total"] != "0" || len(emptyPage["list"].([]any)) != 0 {
		t.Fatal("expected literal search and empty list")
	}
	create := func(name, email string) string {
		return fmt.Sprintf(`{"username":%q,"email":%q,"password":"Start_09","isAdmin":true,"status":0}`, name, email)
	}
	if c.call("PUT", manage, create("Ops09", "ops09@test.invalid"), admin, 1, "") != nil {
		t.Fatal("create result")
	}
	c.call("PUT", manage, create("ops09", "new@test.invalid"), admin, -2, "用户名已存在")
	c.call("PUT", manage, create("Other09", "OPS09@test.invalid"), admin, -2, "邮箱已存在")
	c.call("PUT", manage, create("invalid!", "new@test.invalid"), admin, -2, "用户名为1-20位字母、数字或下划线组合")
	c.call("PUT", manage, create("Other09", "bad"), admin, -2, "请输入有效邮箱地址")
	page := c.call("GET", manage+"/page?pageNum=0&pageSize=0&keyword=%20OPS09%40test%20", "", admin, 1, "").(map[string]any)
	if page["total"] != "1" || len(page["list"].([]any)) != 1 {
		t.Fatal("page count")
	}
	item := page["list"].([]any)[0].(map[string]any)
	if len(item) != 8 || item["username"] != "Ops09" || item["email"] != "ops09@test.invalid" || item["status"] != float64(1) || item["isAdmin"] != false || item["icon"] != "/favicon.ico" || len(item["createTime"].(string)) != 13 || len(item["lastLoginTime"].(string)) != 13 {
		t.Fatal("management projection")
	}
	id := int(item["userId"].(float64))
	query := fmt.Sprintf("?userId=%d", id)
	body := func(fields string) string { return fmt.Sprintf(`{"userId":%d,%s}`, id, fields) }
	change := func(route, fields string) {
		t.Helper()
		if c.call("POST", manage+route, body(fields), admin, 1, "") != nil {
			t.Fatal("expected explicit null")
		}
	}
	web := login("Ops09", "Start_09")
	if len(c.call("GET", "/searchEngine/list", "", web, 1, "").([]any)) != 3 {
		t.Fatal("default engines")
	}
	c.call("GET", manage+"/detail"+query, "", web, -3, "无权限访问")
	change("/admin", `"isAdmin":true`)
	c.call("GET", manage+"/detail"+query, "", web, 1, "")
	change("/admin", `"isAdmin":false`)
	c.call("GET", manage+"/detail"+query, "", web, -3, "无权限访问")
	c.call("POST", manage, body(`"username":"admin","email":"new@test.invalid"`), admin, -2, "用户名已存在")
	change("", `"username":"Edited09","email":"edited09@test.invalid"`)
	c.call("PUT", "/bookmark", `{"name":"目录","path":"","type":1,"url":""}`, web, 1, "")
	c.call("PUT", "/bookmark", `{"name":"中国","path":"","type":0,"url":"about:blank"}`, web, 1, "")
	detail := c.call("GET", manage+"/detail"+query, "", admin, 1, "").(map[string]any)
	if len(detail) != 9 || detail["bookmarkCount"] != "1" || detail["username"] != "Edited09" || detail["email"] != "edited09@test.invalid" {
		t.Fatal("user detail")
	}
	const all = "/user/dealAllUserBookmark"
	c.call("POST", all, `{"delete":true}`, web, -3, "无权限访问")
	if len(c.call("POST", "/bookmark/dealBadBookmark", `{"delete":false}`, web, 1, "").([]any)) != 0 {
		t.Fatal("personal inspection")
	}
	for _, body := range []string{`{"delete":false}`, `{"delete":true}`} {
		if len(c.call("POST", all, body, admin, 1, "").(map[string]any)) != 0 {
			t.Fatal("global inspection")
		}
	}
	version := func(token string) float64 { return c.call("GET", "/user/version", "", token, 1, "").(float64) }
	before, empty := version(web), version(admin)
	c.call("POST", "/bookmark/allPinyinCreate", "{}", admin, 1, "")
	if version(web) != before+1 || version(admin) != empty+1 {
		t.Fatal("full rebuild versions")
	}
	c.call("POST", "/user/updateAllUserIcon", "{}", admin, 1, "")
	plugin := c.call("POST", "/user/pluginSession", "", web, 1, "").(string)
	change("/status", `"status":0`)
	c.status(web, false)
	c.status(plugin, false)
	c.call("POST", "/user/login", `{"str":"Edited09","password":"Start_09"}`, "", -2, "账号已被禁用，请联系管理员")
	change("/status", `"status":1`)
	if os.Getenv("BOOKMARK_TEST_JAVA") != "1" {
		c.status(web, false)
		c.status(plugin, false)
	}
	reset := login("Edited09", "Start_09")
	second := c.call("POST", "/user/pluginSession", "", reset, 1, "").(string)
	change("/resetPassword", `"password":"Changed_09"`)
	c.status(reset, false)
	c.status(second, false)
	if os.Getenv("BOOKMARK_TEST_JAVA") == "1" {
		time.Sleep(time.Second)
	}
	deleted := login("Edited09", "Changed_09")
	c.status(deleted, true)
	c.call("DELETE", manage+query, "", admin, 1, "")
	c.status(deleted, false)
	c.call("GET", manage+"/detail"+query, "", admin, -2, "用户不存在")
	if dir := os.Getenv("BOOKMARK_TEST_STATE"); dir != "" {
		// Keep this account alive across restart to distinguish revocation from a missing owner.
		c.call("PUT", manage, create("Restart09", "restart09@test.invalid"), admin, 1, "")
		active := login("Restart09", "Start_09")
		id = int(c.profile(active, false, false)["userId"].(float64))
		change("/status", `"status":0`)
		change("/status", `"status":1`)
		old := login("Restart09", "Start_09")
		change("/resetPassword", `"password":"Changed_09"`)
		fresh := login("Restart09", "Changed_09")
		c.call("PUT", manage, create("Inactive09", "inactive09@test.invalid"), admin, 1, "")
		inactive := login("Inactive09", "Start_09")
		id = int(c.profile(inactive, false, false)["userId"].(float64))
		change("/status", `"status":0`)
		for key, token := range map[string]string{"managed-inactive": inactive, "managed-disabled": active, "managed-reset": old, "managed-deleted": deleted, "managed-valid": fresh} {
			if err := os.WriteFile(filepath.Join(dir, key), []byte(token), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
}
