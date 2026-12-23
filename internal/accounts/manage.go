package accounts

import (
	"context"
	"errors"
	"strings"
	"unicode/utf16"

	"github.com/jackc/pgx/v5"
)

// Keep the management projection separate from Profile. It must never include
// credentials, even as placeholders.
type ManagedUser struct {
	ID        int64  `json:"userId"`
	Username  string `json:"username"`
	Email     string `json:"email"`
	Icon      string `json:"icon"`
	Created   int64  `json:"createTime,string"`
	LastLogin int64  `json:"lastLoginTime,string"`
	Status    int    `json:"status"`
	Admin     bool   `json:"isAdmin"`
}

type UserPage struct {
	Total int64         `json:"total,string"`
	List  []ManagedUser `json:"list"`
}

type UserDetail struct {
	ManagedUser
	Bookmarks int64 `json:"bookmarkCount,string"`
}

const userColumns = "user_id,username,email,icon,create_time,last_login_time,status,is_admin"

func (s *Service) UserPage(ctx context.Context, page, size int, keyword string) (UserPage, error) {
	const filter = " FROM users WHERE strpos(lower(username),lower($1))>0 OR strpos(lower(email),lower($1))>0"
	keyword = strings.TrimSpace(keyword)
	size = min(max(size, 1), 100)
	var result UserPage
	err := pgx.BeginTxFunc(ctx, s.DB, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT count(*)"+filter, keyword).Scan(&result.Total); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT "+userColumns+filter+" ORDER BY user_id LIMIT $2 OFFSET $3", keyword, size, (max(page, 1)-1)*size)
		if err != nil {
			return err
		}
		result.List, err = pgx.CollectRows(rows, pgx.RowToStructByPos[ManagedUser])
		return err
	})
	return result, err
}

func (s *Service) UserDetail(ctx context.Context, id int64) (UserDetail, error) {
	var u UserDetail
	err := s.DB.QueryRow(ctx, "SELECT "+userColumns+`,(SELECT count(*) FROM bookmark WHERE user_id=$1 AND type=0)
 FROM users WHERE user_id=$1`, id).Scan(&u.ID, &u.Username, &u.Email, &u.Icon, &u.Created, &u.LastLogin, &u.Status, &u.Admin, &u.Bookmarks)
	return u, manageError(err)
}

func manageError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return form("用户不存在")
	}
	switch duplicate(err) {
	case "users_name":
		return form("用户名已存在")
	case "users_email":
		return form("邮箱已存在")
	}
	return err
}

// Java String.length counts UTF-16 units, including two for supplementary characters.
func exceedsUnits(s string, limit int) bool {
	for _, r := range s {
		limit -= utf16.RuneLen(r)
		if limit < 0 {
			return true
		}
	}
	return false
}

func checkProfile(name, email string) error {
	switch {
	case strings.TrimSpace(name) == "":
		return form("用户名不能为空")
	case !usernamePattern.MatchString(name):
		return form("用户名为1-20位字母、数字或下划线组合")
	case strings.TrimSpace(email) == "":
		return form("邮箱不能为空")
	case exceedsUnits(email, 40):
		return form("邮箱最多40个字符")
	case !validEmail(email):
		return form("请输入有效邮箱地址")
	}
	return nil
}

func (s *Service) CreateUser(ctx context.Context, name, email, password string) error {
	if err := checkProfile(name, email); err != nil {
		return err
	}
	if strings.TrimSpace(password) == "" {
		return form("密码不能为空")
	}
	if !passwordPattern.MatchString(password) {
		return form("密码为6-18位组合")
	}
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		_, err := s.create(ctx, tx, name, email, passwordKey(password, randomID()), false, -1)
		return manageError(err)
	})
}

func (s *Service) EditUser(ctx context.Context, id int64, name, email string) error {
	if err := checkProfile(name, email); err != nil {
		return err
	}
	return manageError(s.DB.QueryRow(ctx, "UPDATE users SET username=$2,email=$3 WHERE user_id=$1 RETURNING user_id", id, name, email).Scan(&id))
}

func (s *Service) ResetUserPassword(ctx context.Context, id int64, password string) error {
	if strings.TrimSpace(password) == "" {
		return form("密码不能为空")
	}
	if !passwordPattern.MatchString(password) {
		return form("密码为6-18位数字、字母或下划线")
	}
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var name, email string
		if err := tx.QueryRow(ctx, "SELECT username,email FROM users WHERE user_id=$1 FOR UPDATE", id).Scan(&name, &email); err != nil {
			return manageError(err)
		}
		return resetCredentials(ctx, tx, id, name, email, password)
	})
}

// Serialize changes to the set of enabled administrators. Read the current
// membership after obtaining the lock, in a new READ COMMITTED snapshot.
func (s *Service) changeAccess(ctx context.Context, id int64, removing bool, change func(pgx.Tx) error) error {
	return pgx.BeginTxFunc(ctx, s.DB, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT singleton FROM site_state WHERE singleton FOR UPDATE").Scan(nil); err != nil {
			return err
		}
		var enabledAdmin bool
		if err := tx.QueryRow(ctx, "SELECT is_admin AND status=1 FROM users WHERE user_id=$1 FOR UPDATE", id).Scan(&enabledAdmin); err != nil {
			return manageError(err)
		}
		if removing && enabledAdmin {
			var other bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM users WHERE user_id<>$1 AND status=1 AND is_admin)", id).Scan(&other); err != nil {
				return err
			}
			if !other {
				return failure("系统至少需要保留一个可登录的管理员")
			}
		}
		return change(tx)
	})
}

func (s *Service) SetAdmin(ctx context.Context, id int64, admin bool) error {
	return s.changeAccess(ctx, id, !admin, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE users SET is_admin=$2 WHERE user_id=$1", id, admin)
		return err
	})
}

func (s *Service) SetStatus(ctx context.Context, id int64, status int) error {
	if status != 0 && status != 1 {
		return form("用户状态非法")
	}
	return s.changeAccess(ctx, id, status == 0, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "UPDATE users SET status=$2 WHERE user_id=$1", id, status)
		if err == nil && status == 0 {
			_, err = tx.Exec(ctx, "DELETE FROM sessions WHERE user_id=$1", id)
		}
		return err
	})
}

func (s *Service) DeleteUser(ctx context.Context, id int64) error {
	return s.changeAccess(ctx, id, true, func(tx pgx.Tx) error {
		// Only the login counters lack an owner FK. V3–V8 cascade personal
		// records, including sync mappings, and SET NULL on feedback.
		if _, err := tx.Exec(ctx, `DELETE FROM login_failures f USING users u
 WHERE u.user_id=$1 AND f.identifier IN(lower(u.username),lower(u.email))`, id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `WITH removed AS (DELETE FROM users WHERE user_id=$1 RETURNING user_id)
 INSERT INTO pending_avatar_cleanup SELECT user_id FROM removed`, id)
		return err
	})
}
