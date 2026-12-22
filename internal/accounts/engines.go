package accounts

import (
	"context"
	"errors"
	"net"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf16"

	"github.com/jackc/pgx/v5"
)

type Engine struct {
	ID      int64  `json:"id"`
	UserID  int64  `json:"userId"`
	Checked int    `json:"checked"`
	Name    string `json:"name"`
	URL     string `json:"url"`
	Icon    string `json:"icon"`
}

func (s *Service) Engines(ctx context.Context, id int64) ([]Engine, error) {
	rows, err := s.DB.Query(ctx, "SELECT id,user_id,checked::int,name,url,icon FROM search_engine WHERE user_id=$1 ORDER BY id", id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Engine])
}

var hostname = regexp.MustCompile(`(?i)^([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)*[a-z0-9]([a-z0-9-]*[a-z0-9])?\.?$`)
var invalidURI = regexp.MustCompile(`[\s<>"{}|\\^]`)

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

func (e Engine) validate() error {
	if strings.TrimSpace(e.Icon) == "" || strings.TrimSpace(e.Name) == "" || strings.TrimSpace(e.URL) == "" {
		return failure("请填写完整")
	}
	if exceedsUnits(e.Name, 20) || exceedsUnits(e.Icon, 20) || exceedsUnits(e.URL, 500) {
		return failure("名称、图标最多20个字符，路径最多500个字符")
	}
	if !strings.Contains(e.URL, "%s") {
		return failure("路径中必须包含%s")
	}
	raw := strings.ReplaceAll(e.URL, "%s", "query")
	u, err := url.Parse(raw)
	if err == nil && (u.Scheme == "http" || u.Scheme == "https") && !invalidURI.MatchString(raw) && (hostname.MatchString(u.Hostname()) || net.ParseIP(u.Hostname()) != nil) {
		if _, err := url.QueryUnescape(u.RawQuery); err == nil {
			return nil
		}
	}
	return failure("请填写有效的网页搜索地址")
}

func (s *Service) SaveEngine(ctx context.Context, id int64, e Engine, insert bool) error {
	if err := e.validate(); err != nil {
		return err
	}
	if insert {
		_, err := s.DB.Exec(ctx, "INSERT INTO search_engine(user_id,name,url,icon,checked) VALUES($1,$2,$3,$4,false)", id, e.Name, e.URL, e.Icon)
		return err
	}
	tag, err := s.DB.Exec(ctx, "UPDATE search_engine SET name=$3,url=$4,icon=$5 WHERE user_id=$1 AND id=$2", id, e.ID, e.Name, e.URL, e.Icon)
	if err == nil && tag.RowsAffected() == 0 {
		return missingEngine
	}
	return err
}

var missingEngine = failure("搜索引擎不存在或已删除")

// Serialize default changes and deletion for this owner. Legacy clients
// identify the desired default by its icon instead of its numeric ID.
func (s *Service) SelectEngine(ctx context.Context, id, engineID int64, icon string, remove bool) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT user_id FROM users WHERE user_id=$1 FOR UPDATE", id); err != nil {
			return err
		}
		var checked bool
		err := tx.QueryRow(ctx, `SELECT id,checked FROM search_engine WHERE user_id=$1 AND
 (($3='' AND id=$2) OR ($3<>'' AND icon=$3)) ORDER BY id LIMIT 1 FOR UPDATE`, id, engineID, icon).Scan(&engineID, &checked)
		if errors.Is(err, pgx.ErrNoRows) {
			if icon != "" {
				return failure("搜索引擎不存在")
			}
			return missingEngine
		}
		if err != nil {
			return err
		}
		if remove {
			if checked {
				return failure("默认搜索引擎无法删除")
			}
			_, err = tx.Exec(ctx, "DELETE FROM search_engine WHERE user_id=$1 AND id=$2", id, engineID)
		} else {
			_, err = tx.Exec(ctx, "UPDATE search_engine SET checked=(id=$2) WHERE user_id=$1 AND (checked OR id=$2)", id, engineID)
		}
		return err
	})
}
