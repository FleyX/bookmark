// Package migration is used only by the manual MySQL migration command.
package migration

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"strconv"
	"strings"

	"github.com/FleyX/bookmark/internal/postgres"
	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Source struct {
	Host, Database, User, Password string
	Port                           int
}

func Preflight(ctx context.Context, src Source, targetURL string) error {
	return withSource(ctx, src, targetURL, func(_ *sql.Tx, pool *pgxpool.Pool) error {
		target, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
		if err != nil {
			return errors.New("无法连接 PostgreSQL，请检查数据库地址和凭据")
		}
		defer target.Rollback(ctx)
		return postgres.CheckTarget(ctx, target)
	})
}

func withSource(ctx context.Context, src Source, targetURL string, run func(*sql.Tx, *pgxpool.Pool) error) error {
	cfg := mysql.NewConfig()
	cfg.ParseTime = true
	// Read current AUTO_INCREMENT counters, not cached information_schema statistics.
	cfg.Params = map[string]string{"information_schema_stats_expiry": "0"}
	cfg.Net = "tcp"
	cfg.Addr = net.JoinHostPort(src.Host, strconv.Itoa(src.Port))
	cfg.DBName, cfg.User, cfg.Passwd = src.Database, src.User, src.Password
	cfg.Logger = &mysql.NopLogger{}
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return errors.New("MySQL 连接配置无效")
	}
	db := sql.OpenDB(connector)
	defer db.Close()
	source, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return errors.New("无法连接 MySQL 或开启只读事务，请检查地址、库名和凭据")
	}
	defer source.Rollback()
	if err := checkHistory(ctx, source); err != nil {
		return err
	}

	pool, err := postgres.Open(ctx, targetURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	return run(source, pool)
}

type entry struct {
	rank                               int
	version, kind, script, description string
	checksum                           sql.NullInt32
	success                            bool
}

func checkHistory(ctx context.Context, tx *sql.Tx) error {
	unreadable := errors.New("无法判定 MySQL Flyway 历史，请检查 flyway_schema_history 表、记录和读取权限")
	rows, err := tx.QueryContext(ctx, `SELECT installed_rank, version, type, script, description, checksum, success
		FROM flyway_schema_history ORDER BY installed_rank LIMIT 34`)
	if err != nil {
		return unreadable
	}
	defer rows.Close()
	var history []entry
	for rows.Next() {
		var e entry
		if rows.Scan(&e.rank, &e.version, &e.kind, &e.script, &e.description, &e.checksum, &e.success) != nil {
			return unreadable
		}
		history = append(history, e)
	}
	if rows.Err() != nil {
		return unreadable
	}
	return validateHistory(history)
}

func validateHistory(history []entry) error {
	if len(history) == 0 {
		return errors.New("MySQL Flyway 历史为空，无法判定版本")
	}
	for i, e := range history {
		if !e.success {
			return errors.New("MySQL Flyway 历史包含失败记录")
		}
		if i >= 33 {
			return errors.New("MySQL Flyway 历史超出 V33，拒绝迁移")
		}
		if e.rank != i+1 || e.version != strconv.Itoa(i+1) {
			return errors.New("MySQL Flyway 版本缺失、重复或顺序异常，要求连续至 V33")
		}
		// The Java application enables baseline-on-migrate with default V1.
		if i == 0 && e.kind == "BASELINE" && !e.checksum.Valid {
			continue
		}
		want := scripts[i+1]
		_, description, _ := strings.Cut(want.name, "__")
		if e.kind != "SQL" || e.script != want.name || e.description != strings.TrimSuffix(description, ".sql") ||
			!e.checksum.Valid || e.checksum.Int32 != want.checksum {
			return errors.New("MySQL Flyway 脚本、描述或校验值不符，请核对 V" + strconv.Itoa(i+1))
		}
	}
	if len(history) != 33 {
		return errors.New("MySQL Flyway 当前版本为 V" + strconv.Itoa(len(history)) + "，请先升级至 V33")
	}
	return nil
}
