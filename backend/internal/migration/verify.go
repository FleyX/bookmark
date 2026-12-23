package migration

import (
	"errors"
	"fmt"
)

var identities = []struct{ source, target, column string }{
	{"user", "users", "user_id"},
	{"search_engine", "search_engine", "id"},
	{"feedback", "feedback", "feedback_id"},
	{"notify_announce", "notify_announce", "notify_announce_id"},
	{"bookmark", "bookmark", "bookmark_id"},
	{"pin_bookmark", "pin_bookmark", "id"},
}

func (t *transfer) highWater() error {
	for _, id := range identities {
		var next int64
		err := t.source.QueryRowContext(t.ctx, `SELECT AUTO_INCREMENT FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name=?`, id.source).Scan(&next)
		if err != nil || next < 1 {
			return fmt.Errorf("%s 无法读取源库自增编号", id.target)
		}
		t.next[id.target] = next
	}
	return nil
}

func (t *transfer) verify() error {
	// All ordinary ownership constraints (including both owners of a
	// mapping) are enforced immediately by V3-V8 keys during COPY.
	for _, check := range []struct{ query, reason string }{
		{"SELECT EXISTS(SELECT FROM users WHERE status=1 AND is_admin)", "缺少启用的管理员，拒绝自动提权"},
		{`SELECT NOT EXISTS(SELECT FROM users a JOIN users b ON lower(a.username)=lower(b.email) WHERE a.user_id<>b.user_id)`, "登录身份冲突"},
		{`SELECT NOT EXISTS(SELECT FROM bookmark b WHERE b.path<>'' AND NOT EXISTS (
        SELECT FROM bookmark p WHERE p.user_id=b.user_id AND p.type=1 AND p.bookmark_id=substring(b.path from '[0-9]+$')::bigint
        AND p.path||'.'||p.bookmark_id=b.path))`, "目录引用或归属异常"},
		{`SELECT NOT EXISTS(SELECT FROM sessions UNION ALL SELECT FROM reset_codes UNION ALL SELECT FROM email_changes UNION ALL SELECT FROM password_checks)`, "旧会话或验证记录异常"},
	} {
		var ok bool
		if t.target.QueryRow(t.ctx, check.query).Scan(&ok) != nil || !ok {
			return errors.New(check.reason)
		}
	}
	fmt.Fprintln(&t.report, "账号身份、管理员、引用和归属校验通过。旧会话、验证码及验证链接未导入。版本配置使用部署版本。")
	for _, id := range identities {
		var low, high int64
		if t.target.QueryRow(t.ctx, fmt.Sprintf("SELECT coalesce(min(%s),1),coalesce(max(%s),0) FROM %s", id.column, id.column, id.target)).Scan(&low, &high) != nil || low < 1 {
			return fmt.Errorf("%s 编号校验失败", id.target)
		}
		next := max(high+1, t.next[id.target])
		// V33 and sync revisions use signed 32-bit IDs. Refuse overflow.
		if next < 1 || next > 2147483647 {
			return fmt.Errorf("%s 编号超出兼容范围", id.target)
		}
		var actual int64
		if t.target.QueryRow(t.ctx, "SELECT setval(pg_get_serial_sequence($1,$2),$3,false)", id.target, id.column, next).Scan(&actual) != nil || actual != next {
			return fmt.Errorf("%s 自增编号设置失败", id.target)
		}
		var called bool
		if t.target.QueryRow(t.ctx, "SELECT last_value,is_called FROM "+id.target+"_"+id.column+"_seq").Scan(&actual, &called) != nil || actual != next || called {
			return fmt.Errorf("%s 自增编号校验失败", id.target)
		}
		fmt.Fprintf(&t.report, "%s 编号校验通过 最大=%d 下一个=%d\n", id.target, high, next)
	}
	return nil
}

// Compare independent counts before adding recovery folders. The shared
// default icon is a placeholder normalized to empty by the V7 trigger.
func (t *transfer) verifyTotals() error {
	for _, metric := range []struct{ name, source, target string }{
		{"启用管理员", "SELECT count(*) FROM user WHERE status=1 AND isAdmin=1", "SELECT count(*) FROM users WHERE status=1 AND is_admin"},
		{"禁用账号", "SELECT count(*) FROM user WHERE status=0", "SELECT count(*) FROM users WHERE status=0"},
		{"头像引用", "SELECT count(*) FROM user WHERE length(icon)>0", "SELECT count(*) FROM users WHERE icon<>''"},
		{"目录", "SELECT count(*) FROM bookmark WHERE type=1", "SELECT count(*) FROM bookmark WHERE type=1"},
		{"书签", "SELECT count(*) FROM bookmark WHERE type=0", "SELECT count(*) FROM bookmark WHERE type=0"},
		{"访问次数", "SELECT coalesce(sum(visitNum),0) FROM bookmark", "SELECT coalesce(sum(visit_num),0) FROM bookmark"},
		{"图标引用", "SELECT count(*) FROM bookmark WHERE length(icon)>0 AND BINARY icon <> '/static/img/default-website-icon.svg'", "SELECT count(*) FROM bookmark WHERE icon<>''"},
	} {
		var src, dst int64
		if t.source.QueryRowContext(t.ctx, metric.source).Scan(&src) != nil || t.target.QueryRow(t.ctx, metric.target).Scan(&dst) != nil || src != dst {
			return fmt.Errorf("%s总数校验失败", metric.name)
		}
		fmt.Fprintf(&t.report, "%s 源=%d 导入=%d 差异=%d\n", metric.name, src, dst, dst-src)
	}
	return nil
}
