package remote

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/FleyX/bookmark/internal/accounts/domain"
	"github.com/FleyX/bookmark/internal/apperr"
)

type GitHub struct {
	ClientID, Secret string
	Transport        http.RoundTripper
	ProxyEnabled     bool
}

func (g GitHub) request(req *http.Request, out any) error {
	client := http.Client{Transport: g.Transport, Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return errors.New("GitHub 请求失败")
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out)
}

func (g GitHub) Lookup(ctx context.Context, code string) (domain.Identity, error) {
	var user struct {
		ID           int64
		Login, Email string
	}
	var result struct {
		Token string `json:"access_token"`
	}
	form := url.Values{"client_id": {g.ClientID}, "client_secret": {g.Secret}, "code": {code}}
	req, _ := http.NewRequestWithContext(ctx, "POST", "https://github.com/login/oauth/access_token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if g.ClientID == "" || g.Secret == "" || g.request(req, &result) != nil {
		return domain.Identity{}, apperr.Rule("GitHub 授权请求失败，请稍后重试")
	}
	if result.Token == "" {
		return domain.Identity{}, apperr.Rule("github登陆失败，请稍后重试")
	}
	req, _ = http.NewRequestWithContext(ctx, "GET", "https://api.github.com/user", nil)
	req.Header.Set("Authorization", "token "+result.Token)
	if g.request(req, &user) != nil || user.ID <= 0 {
		return domain.Identity{}, apperr.Rule("登录异常，请稍后重试")
	}
	return domain.Identity(user), nil
}
