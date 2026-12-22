// Package accounts manages identities and independent, revocable sessions.
package accounts

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	DB     *pgxpool.Pool
	Secret []byte
	Host   string
	Mail   func(context.Context, string, string, string) error
	GitHub GitHub
}

type User struct {
	ID    int64
	Admin bool
}

type Error struct {
	Code    int
	Message string
}

func (e *Error) Error() string { return e.Message }
func form(msg string) error    { return &Error{-2, msg} }
func failure(msg string) error { return &Error{0, msg} }

var (
	ErrSession      = &Error{-1, "您尚未登录"}
	disabled        = form("账号已被禁用，请联系管理员")
	passwordPattern = regexp.MustCompile(`^\w{6,18}$`)
	usernamePattern = regexp.MustCompile(`^\w{1,20}$`)
)

func duplicate(err error) string {
	var e *pgconn.PgError
	if errors.As(err, &e) && e.Code == "23505" {
		return e.ConstraintName
	}
	return ""
}

func (s *Service) Initialize(ctx context.Context, password string) error {
	if strings.TrimSpace(string(s.Secret)) == "" {
		return errors.New("缺少 JWT_SECRET")
	}
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var initialized, occupied bool
		if err := tx.QueryRow(ctx, "SELECT accounts_initialized FROM site_state WHERE singleton FOR UPDATE").Scan(&initialized); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM users)").Scan(&occupied); err != nil {
			return err
		}
		if initialized {
			return nil
		}
		if !occupied {
			if !passwordPattern.MatchString(password) {
				return errors.New("首次启动请设置 INITIAL_ADMIN_PASSWORD（6 到 18 位字母、数字或下划线）")
			}
			if _, err := create(ctx, tx, "admin", "admin@example.com", passwordKey(password, randomID()), true, -1); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, "UPDATE site_state SET accounts_initialized=true")
		return err
	})
}

func create(ctx context.Context, tx pgx.Tx, name, email, hash string, admin bool, githubID int64) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, `INSERT INTO users(username,email,password,is_admin,github_id,create_time,last_login_time)
 VALUES($1,$2,$3,$4,$5,$6,$6) RETURNING user_id`, name, email, hash, admin, githubID, time.Now().UnixMilli()).Scan(&id)
	if err != nil {
		return 0, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO search_engine(user_id,checked,name,url,icon) VALUES
 ($1,true,'百度','https://www.baidu.com/s?ie=UTF-8&wd=%s','icon-baidu'),
 ($1,false,'必应','https://www.bing.com/search?q=%s','icon-bing'),
 ($1,false,'谷歌','https://www.google.com/search?q=%s','icon-google')`, id)
	return id, err
}

func (s *Service) Register(ctx context.Context, name, email, password string) (string, error) {
	switch {
	case strings.TrimSpace(name) == "":
		return "", form("用户名不能为空")
	case !usernamePattern.MatchString(name):
		return "", form("用户名为1-20位数字、字母或下划线")
	case strings.TrimSpace(password) == "":
		return "", form("密码不能为空")
	case !passwordPattern.MatchString(password):
		return "", form("密码为6-18位组合")
	case strings.TrimSpace(email) == "":
		return "", form("邮箱不能为空")
	case len([]rune(email)) > 40:
		return "", form("邮箱最长40位")
	case !validEmail(email):
		return "", form("请输入正确的邮箱")
	}
	var token string
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		id, err := create(ctx, tx, name, email, passwordKey(password, randomID()), false, -1)
		switch duplicate(err) {
		case "users_name":
			return form("用户名已经被注册")
		case "users_email":
			return form("邮箱已经被注册")
		}
		if err != nil {
			return err
		}
		token, err = s.issue(ctx, tx, id, expiry(true))
		return err
	})
	return token, err
}

type Profile struct {
	ID         int64  `json:"userId"`
	GitHubID   int64  `json:"githubId,string"`
	Username   string `json:"username"`
	Email      string `json:"email"`
	NewEmail   string `json:"newEmail"`
	Icon       string `json:"icon"`
	NoPassword bool   `json:"noPassword"`
	Password   string `json:"password"` // Compatibility key only. Never serialize credentials.
	Created    int64  `json:"createTime,string"`
	LastLogin  int64  `json:"lastLoginTime,string"`
	Version    int    `json:"version"`
	Status     int    `json:"status"`
	Active     string `json:"lastActiveTime"`
	Admin      bool   `json:"isAdmin"`
}

func (s *Service) Profile(ctx context.Context, id int64) (Profile, error) {
	var p Profile
	err := s.DB.QueryRow(ctx, `SELECT user_id,github_id,username,email,new_email,icon,password='',create_time,last_login_time,
 version,status,to_char(last_active_time,'YYYY-MM-DD HH24:MI:SS'),is_admin FROM users WHERE user_id=$1 AND status=1`, id).
		Scan(&p.ID, &p.GitHubID, &p.Username, &p.Email, &p.NewEmail, &p.Icon, &p.NoPassword, &p.Created, &p.LastLogin, &p.Version, &p.Status, &p.Active, &p.Admin)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrSession
	}
	return p, err
}
