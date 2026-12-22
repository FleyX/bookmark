package api_test

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

type client struct {
	t      *testing.T
	origin string
}

func (c client) call(method, route, body, token string, code int, message string) any {
	c.t.Helper()
	req, err := http.NewRequest(method, c.origin+"/bookmark/api"+route, strings.NewReader(body))
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("jwt-token", token)
	}
	resp, err := (&http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	var got map[string]any
	if err != nil || resp.StatusCode != 200 || json.Unmarshal(b, &got) != nil || len(got) != 3 {
		c.t.Fatalf("%s HTTP %d, invalid result", route, resp.StatusCode)
	}
	var want any
	if message != "" {
		want = message
	}
	_, hasMessage := got["message"]
	data, hasData := got["data"]
	if got["code"] != float64(code) || !hasMessage || got["message"] != want || !hasData || code != 1 && data != nil {
		c.t.Fatalf("%s got code %v message %v, want %d %s", route, got["code"], got["message"], code, message)
	}
	return data
}

func (c client) status(token string, valid bool) {
	c.t.Helper()
	if valid {
		if c.call("GET", "/user/loginStatus", "", token, 1, "") != nil {
			c.t.Fatal("expected explicit null")
		}
	} else {
		c.call("GET", "/user/loginStatus", "", token, -1, "您尚未登录")
	}
}

func (c client) profile(token string, admin, noPassword bool) map[string]any {
	c.t.Helper()
	p := c.call("GET", "/user/currentUserInfo", "", token, 1, "").(map[string]any)
	if _, ok := p["password"].(string); !ok || (os.Getenv("BOOKMARK_TEST_JAVA") != "1" && p["password"] != "") ||
		p["noPassword"] != noPassword || p["isAdmin"] != admin || p["status"] != float64(1) || p["userId"].(float64) < 1 ||
		p["githubId"].(string) == "" || len(p["createTime"].(string)) != 13 || len(p["lastLoginTime"].(string)) != 13 ||
		len(p["lastActiveTime"].(string)) != 19 || len(p) != 14 {
		c.t.Fatal("unexpected profile shape, permissions or credential disclosure")
	}
	return p
}

func expires(t *testing.T, token string) int64 {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatal("invalid JWT")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	var claims struct {
		Exp         int64
		UserID, JTI string
	}
	if err != nil || json.Unmarshal(payload, &claims) != nil || claims.Exp <= time.Now().Unix() || claims.UserID == "" || claims.JTI == "" {
		t.Fatal("invalid session claims")
	}
	return claims.Exp
}

// Mutating cross-backend scenarios. Run only on an explicitly selected
// disposable loopback site. No production credentials are used.
func TestLiveAccounts(t *testing.T) {
	origin := os.Getenv("BOOKMARK_TEST_ACCOUNTS")
	if origin == "" {
		t.Skip("需要隔离账号站点")
	}
	if !strings.HasPrefix(origin, "http://127.0.0.1:") {
		t.Fatal("only loopback test servers are allowed")
	}
	c := client{t, origin}
	name := fmt.Sprintf("U%d", time.Now().UnixMicro())
	email := name + "@test.invalid"
	register := func(name, email string) string {
		return fmt.Sprintf(`{"username":%q,"email":%q,"password":"Sample_123","isAdmin":true,"status":0}`, name, email)
	}
	login := func(key, pass string) string { return fmt.Sprintf(`{"str":%q,"password":%q}`, key, pass) }
	web := c.call("PUT", "/user", register(name, email), "", 1, "").(string)
	if ttl := expires(t, web) - time.Now().Unix(); ttl < 300*86400-10 || ttl > 300*86400+1 {
		t.Fatal("registration lifetime")
	}
	p := c.profile(web, false, false)
	if p["username"] != name || p["email"] != email || p["githubId"] != "-1" || p["newEmail"] != "" || p["icon"] != "/favicon.ico" {
		t.Fatal("profile defaults")
	}
	c.call("PUT", "/user", register(strings.ToLower(name), "b"+email), "", -2, "用户名已经被注册")
	c.call("PUT", "/user", register("b"+name, strings.ToLower(email)), "", -2, "邮箱已经被注册")
	c.call("PUT", "/user", register("invalid!", email), "", -2, "用户名为1-20位数字、字母或下划线")
	c.call("GET", "/user/manage/page", "", web, -3, "无权限访问")
	c.call("POST", "/user/oAuthLogin", `{"type":"other"}`, "", 0, "不支持的登陆方式other")
	c.call("POST", "/user/checkPassword", `{"password":"wrong"}`, web, -2, "密码错误,请重试")
	if len(c.call("POST", "/user/checkPassword", `{"password":"Sample_123"}`, web, 1, "").(string)) != 32 {
		t.Fatal("actionId")
	}
	c.call("POST", "/baseInfo/password", `{"password":"123456"}`, web, -2, "密码为6-20位数字和字母组合")
	c.call("POST", "/baseInfo/password", `{"oldPassword":"bad","password":"New123"}`, web, 0, "旧密码错误")
	c.call("POST", "/baseInfo/password", `{"oldPassword":"Sample_123","password":"New123"}`, web, 1, "")
	c.call("POST", "/user/login", login(name, "Sample_123"), "", -2, "账号密码错误")
	other := c.call("POST", "/user/login", login(strings.ToLower(email), "New123"), "", 1, "").(string)
	if ttl := expires(t, other) - time.Now().Unix(); ttl < 7190 || ttl > 7201 {
		t.Fatal("login lifetime")
	}
	plugin := c.call("POST", "/user/pluginSession", "", other, 1, "").(string)
	if other == plugin || expires(t, plugin) != expires(t, other) {
		t.Fatal("plugin must be distinct and inherit expiry")
	}
	c.status(plugin, true)
	c.call("POST", "/user/logout", "", other, 1, "")
	c.status(other, false)
	c.status(plugin, true)
	c.call("POST", "/user/logout", "", plugin, 1, "")
	c.status(plugin, false)
	c.status(web, true)
	c.call("GET", "/baseInfo/verifyEmail?secret=bad", "", web, 0, "验证链接已失效，请重新申请")
	c.call("POST", "/user/resetPassword", fmt.Sprintf(`{"email":%q,"password":"New321","authCode":"wrong"}`, email), "", -2, "验证码错误")
	c.call("POST", "/user/login", login(name, "New123"), "", 1, "")
	for range 5 {
		c.call("POST", "/user/login", login(name, "bad"), "", -2, "账号密码错误")
	}
	c.call("POST", "/user/login", login(name, "New123"), "", -2, "您已连续输错密码5次，请30分钟后再试，或联系管理员处理")
}
