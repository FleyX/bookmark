package accounts

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type GitHub struct {
	ClientID, Secret string
	Transport        http.RoundTripper
	ProxyEnabled     bool
}

type identity struct {
	ID           int64
	Login, Email string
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

func (g GitHub) lookup(ctx context.Context, code string) (identity, error) {
	var user identity
	var result struct {
		Token string `json:"access_token"`
	}
	form := url.Values{"client_id": {g.ClientID}, "client_secret": {g.Secret}, "code": {code}}
	req, _ := http.NewRequestWithContext(ctx, "POST", "https://github.com/login/oauth/access_token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if g.ClientID == "" || g.Secret == "" || g.request(req, &result) != nil {
		return user, failure("GitHub 授权请求失败，请稍后重试")
	}
	if result.Token == "" {
		return user, failure("github登陆失败，请稍后重试")
	}
	req, _ = http.NewRequestWithContext(ctx, "GET", "https://api.github.com/user", nil)
	req.Header.Set("Authorization", "token "+result.Token)
	if g.request(req, &user) != nil || user.ID <= 0 {
		return user, failure("登录异常，请稍后重试")
	}
	return user, nil
}

func (s *Service) OAuth(ctx context.Context, kind, code string, remember bool) (string, error) {
	if kind != "github" {
		return "", failure("不支持的登陆方式" + kind)
	}
	user, err := s.GitHub.lookup(ctx, code)
	if err != nil {
		return "", err
	}
	var token string
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		id, err := s.githubAccount(ctx, tx, user)
		if err != nil {
			return err
		}
		token, err = s.issue(ctx, tx, id, expiry(remember))
		return err
	})
	return token, err
}

func (s *Service) githubAccount(ctx context.Context, tx pgx.Tx, user identity) (int64, error) {
	var id, linked int64
	var enabled bool
	err := tx.QueryRow(ctx, "SELECT user_id,status=1 FROM users WHERE github_id=$1 FOR UPDATE", user.ID).Scan(&id, &enabled)
	if err == nil {
		if !enabled {
			return 0, disabled
		}
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, err
	}
	if strings.TrimSpace(user.Email) == "" || len([]rune(user.Email)) > 40 {
		return 0, form("首次 GitHub 登录需要公开邮箱，长度不超过40位")
	}
	err = tx.QueryRow(ctx, `SELECT user_id,github_id,status=1 FROM users WHERE lower(email)=lower($1) FOR UPDATE`, user.Email).Scan(&id, &linked, &enabled)
	if err == nil {
		if linked > 0 && linked != user.ID {
			return 0, form("该邮箱已绑定其他 GitHub 账号")
		}
		if !enabled {
			return 0, disabled
		}
		_, err = tx.Exec(ctx, "UPDATE users SET github_id=$1 WHERE user_id=$2", user.ID, id)
		return id, err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, err
	}
	var taken bool
	if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM users WHERE lower(username)=lower($1))", user.Login).Scan(&taken); err != nil {
		return 0, err
	}
	if taken || len(user.Login) > 20 || strings.TrimSpace(user.Login) == "" {
		user.Login = randomID()[:8]
	}
	return s.create(ctx, tx, user.Login, user.Email, "", false, user.ID)
}
