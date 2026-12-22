package postgres

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Open only configures the connection pool. Migration preflight must be able
// to inspect an empty database without initializing a new site.
func Open(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	if strings.TrimSpace(dsn) == "" {
		return nil, errors.New("缺少 BOOKMARK_DATABASE_URL")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		// Parse errors can include the complete connection string.
		return nil, errors.New("BOOKMARK_DATABASE_URL 格式无效")
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = "public"
	return pgxpool.NewWithConfig(ctx, cfg)
}

func checkVersion(number int) error {
	if number < 160000 {
		return fmt.Errorf("需要 PostgreSQL 16 或更高版本，当前主版本为 %d", number/10000)
	}
	return nil
}

func checkServer(ctx context.Context, tx pgx.Tx) error {
	var number int
	if err := tx.QueryRow(ctx, "SELECT current_setting('server_version_num')::int").Scan(&number); err != nil {
		return errors.New("无法读取 PostgreSQL 版本")
	}
	return checkVersion(number)
}

func hasRelations(ctx context.Context, tx pgx.Tx) (bool, error) {
	var occupied bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (
            SELECT FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE n.nspname !~ '^pg_' AND n.nspname <> 'information_schema'
        )`).Scan(&occupied)
	return occupied, err
}

// CheckTarget runs in a read-only preflight or under the bootstrap lock.
func CheckTarget(ctx context.Context, tx pgx.Tx) error {
	if err := checkServer(ctx, tx); err != nil {
		return err
	}
	occupied, err := hasRelations(ctx, tx)
	if err != nil {
		return errors.New("无法判断 PostgreSQL 目标库是否为空")
	}
	if occupied {
		return errors.New("PostgreSQL 目标库非空，请使用独立空库")
	}
	return nil
}

//go:embed migrations/*.sql
var migrations embed.FS

// Initialize commits the entire upgrade before the caller opens a listener.
func Initialize(ctx context.Context, db *pgxpool.Pool) error {
	tx, err := bootstrap(ctx, db)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if err := checkServer(ctx, tx); err != nil {
		return err
	}

	version, err := currentVersion(ctx, tx)
	if err != nil {
		return err
	}
	if err := upgrade(ctx, tx, version); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Use a new snapshot after taking the lock even if the database defaults
// to repeatable read. Never queue a fresh install behind an import.
func bootstrap(ctx context.Context, db *pgxpool.Pool) (pgx.Tx, error) {
	tx, err := db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return nil, errors.New("无法连接 PostgreSQL，请检查数据库地址和凭据")
	}
	var locked bool
	if tx.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock(70616001)").Scan(&locked) != nil || !locked {
		tx.Rollback(ctx)
		return nil, errors.New("站点正在初始化或迁移，请稍后重试")
	}
	return tx, nil
}

// BeginImport persists a non-servable V1 marker before any business writes.
// A lost connection during the second transaction leaves just that marker.
func BeginImport(ctx context.Context, db *pgxpool.Pool) (pgx.Tx, error) {
	marker, err := bootstrap(ctx, db)
	if err != nil {
		return nil, err
	}
	defer marker.Rollback(ctx)
	if err := CheckTarget(ctx, marker); err != nil {
		return nil, err
	}
	if apply(ctx, marker, 1) != nil {
		return nil, errors.New("无法创建迁移状态，请检查目标库权限")
	}
	if _, err := marker.Exec(ctx, "UPDATE site_state SET status='importing'"); err != nil || marker.Commit(ctx) != nil {
		return nil, errors.New("无法确认迁移状态，请核对目标库")
	}
	tx, err := bootstrap(ctx, db)
	if err != nil {
		return nil, err
	}
	var version int
	const state = "SELECT schema_version FROM site_state WHERE singleton AND status='importing' FOR UPDATE"
	if checkServer(ctx, tx) != nil || tx.QueryRow(ctx, state).Scan(&version) != nil ||
		version != 1 || upgrade(ctx, tx, version) != nil {
		tx.Rollback(ctx)
		return nil, errors.New("目标库状态异常或建表失败，拒绝迁移")
	}
	return tx, nil
}

func upgrade(ctx context.Context, tx pgx.Tx, version int) error {
	files, err := migrations.ReadDir("migrations")
	if err != nil {
		return err
	}
	if version > len(files) {
		return fmt.Errorf("数据库版本 V%d 高于程序支持的 V%d", version, len(files))
	}
	for next := version + 1; next <= len(files); next++ {
		if err := apply(ctx, tx, next); err != nil {
			return err
		}
	}
	// Detect missing tables/columns even on a restart with no pending SQL.
	if _, err := tx.Exec(ctx, "SELECT code, value, description FROM global_config LIMIT 0"); err != nil {
		return fmt.Errorf("全局配置表不完整: %w", err)
	}
	return nil
}

func apply(ctx context.Context, tx pgx.Tx, next int) error {
	names, err := fs.Glob(migrations, fmt.Sprintf("migrations/V%d__*.sql", next))
	if err != nil || len(names) != 1 {
		return fmt.Errorf("数据库迁移 V%d 缺失或重复", next)
	}
	sql, err := migrations.ReadFile(names[0])
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, string(sql)); err != nil {
		return fmt.Errorf("执行 V%d 失败: %w", next, err)
	}
	if _, err := tx.Exec(ctx, "UPDATE site_state SET schema_version = $1", next); err != nil {
		return err
	}
	return nil
}

// Only an empty database may lack site_state. A missing row or any status
// other than ready must never fall through to new-site initialization.
func currentVersion(ctx context.Context, tx pgx.Tx) (int, error) {
	var initialized bool
	if err := tx.QueryRow(ctx, "SELECT to_regclass('public.site_state') IS NOT NULL").Scan(&initialized); err != nil {
		return 0, err
	}
	if !initialized {
		occupied, err := hasRelations(ctx, tx)
		if err != nil {
			return 0, err
		}
		if occupied {
			return 0, errors.New("非空数据库缺少站点状态，拒绝初始化")
		}
		return 0, nil
	}
	var version int
	var status string
	err := tx.QueryRow(ctx, "SELECT schema_version, status FROM site_state WHERE singleton FOR UPDATE").Scan(&version, &status)
	if err != nil || version < 1 {
		return 0, errors.New("站点状态缺失或无效")
	}
	if status != "ready" {
		return 0, errors.New("存量站点迁移未完成，拒绝启动")
	}
	return version, nil
}

func GlobalConfig(ctx context.Context, db *pgxpool.Pool) (map[string]string, error) {
	rows, err := db.Query(ctx, "SELECT code, value FROM global_config")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := make(map[string]string)
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, err
		}
		values[key] = value
	}
	return values, rows.Err()
}
