package migration

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/FleyX/bookmark"
	"github.com/FleyX/bookmark/internal/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type transfer struct {
	ctx     context.Context
	source  *sql.Tx
	target  pgx.Tx
	release bookmark.Release
	report  bytes.Buffer
	owners  map[int64]bool
	nodes   map[int64]*node
	pairs   map[string]pair
	next    map[string]int64
}

func Transfer(ctx context.Context, src Source, url string, release bookmark.Release, out io.Writer) error {
	if release.AppVersion != "2.0.0" {
		return errors.New("迁移仅允许网页版版本号 2.0.0")
	}
	return withSource(ctx, src, url, func(source *sql.Tx, pool *pgxpool.Pool) error {
		tx, err := postgres.BeginImport(ctx, pool)
		if err != nil {
			return err
		}
		defer tx.Rollback(ctx)
		t := transfer{
			ctx: ctx, source: source, target: tx, release: release,
			owners: map[int64]bool{}, nodes: map[int64]*node{},
			pairs: map[string]pair{}, next: map[string]int64{},
		}
		if err := t.run(); err != nil {
			return fmt.Errorf("迁移未完成（请保留现场并换用新空库重试）：%w", err)
		}
		if _, err := out.Write(t.report.Bytes()); err != nil {
			return errors.New("报告输出失败，迁移未提交")
		}
		tag, err := tx.Exec(ctx, "UPDATE site_state SET accounts_initialized=true,status='ready' WHERE singleton AND status='importing'")
		if err != nil || tag.RowsAffected() != 1 {
			return errors.New("迁移状态更新失败")
		}
		if tx.Commit(ctx) != nil {
			return errors.New("无法确认提交结果，请先核对目标库状态，勿覆盖")
		}
		_, err = fmt.Fprintln(out, "迁移完成。网页版 2.0.0，未启动服务。")
		if err != nil {
			return errors.New("已提交，完成信息输出失败")
		}
		return nil
	})
}

type relation struct {
	name, columns, query string
	row                  func(*sql.Rows) ([]any, error)
}

func (t *transfer) run() error {
	if err := t.highWater(); err != nil {
		return err
	}
	for _, r := range []relation{
		{"users", "user_id github_id username email icon password create_time last_login_time version status is_admin last_active_time last_sync_announce_date",
			"SELECT userId,githubId,username,email,icon,password,createTime,lastLoginTime,version,status,isAdmin,lastActiveTime,lastSyncAnnounceDate FROM user", t.user},
		{"search_engine", "id user_id checked name url icon", "SELECT id,userId,checked,COALESCE(name,''),COALESCE(url,''),COALESCE(icon,'') FROM search_engine", engine},
		{"global_config", "code value description", "SELECT code,value,description FROM global_config", t.config},
		{"feedback", "feedback_id user_id type content", "SELECT feedbackId,userId,type,content FROM feedback", feedback},
		{"notify_announce", "notify_announce_id sender_id title content created_date start_date end_date", "SELECT notifyAnnounceId,senderId,title,content,createdDate,startDate,endDate FROM notify_announce", t.announcement},
		{"user_notify_announce", "user_id notify_announce_id status read_date", "SELECT userId,notifyAnnounceId,status,readDate FROM user_notify_announce", notice},
		{"bookmark", "bookmark_id user_id path type name url icon sort add_time create_time visit_num search_key", "SELECT bookmarkId,userId,path,type,name,url,icon,sort,addTime,createTime,visitNum FROM bookmark ORDER BY bookmarkId", t.bookmark},
		{"pin_bookmark", "id user_id bookmark_id sort create_date", "SELECT id,userId,bookmarkId,sort,COALESCE(createDate,0) FROM pin_bookmark", t.pin},
		{"bookmark_sync_pair", "pair_id user_id profile_uuid chrome_root_id app_root_bookmark_id create_time update_time last_operation_id last_operation_accepted_at last_operation_result", "SELECT pairId,userId,profileUuid,chromeRootId,appRootBookmarkId,createTime,updateTime,lastOperationId,lastOperationAcceptedAt,lastOperationResult FROM bookmark_sync_pair", t.pair},
		{"bookmark_sync_item", "user_id pair_id app_bookmark_id chrome_id create_time", "SELECT pairId,appBookmarkId,chromeId,createTime FROM bookmark_sync_item", t.item},
	} {
		if err := t.copy(r); err != nil {
			return err
		}
	}
	if err := t.verifyTotals(); err != nil {
		return err
	}
	if err := t.recoverTree(); err != nil {
		return err
	}
	return t.verify()
}

// The source queries never filter rows. Only positively identified dead
// references return a nil row. Never propagate a driver error or row data.
func (t *transfer) copy(r relation) error {
	rows, err := t.source.QueryContext(t.ctx, r.query)
	if err != nil {
		return fmt.Errorf("%s 源表读取失败", r.name)
	}
	defer rows.Close()
	var total, skipped int64
	var failure error
	n, err := t.target.CopyFrom(t.ctx, pgx.Identifier{r.name}, strings.Fields(r.columns), pgx.CopyFromFunc(func() ([]any, error) {
		for rows.Next() {
			total++
			values, err := r.row(rows)
			if err != nil {
				failure = err
				return nil, err
			}
			if values != nil {
				return values, nil
			}
			skipped++
		}
		return nil, rows.Err()
	}))
	if failure != nil {
		return fmt.Errorf("%s：%w", r.name, failure)
	}
	if err != nil {
		return fmt.Errorf("%s 复制失败，请检查字段、身份唯一性、引用及归属", r.name)
	}
	var actual int64
	if t.target.QueryRow(t.ctx, "SELECT count(*) FROM "+r.name).Scan(&actual) != nil || n != actual || actual+skipped != total {
		return fmt.Errorf("%s 数量校验失败", r.name)
	}
	fmt.Fprintf(&t.report, "%s 源=%d 导入=%d 跳过=%d 差异=%d\n", r.name, total, actual, skipped, actual-total)
	if r.name == "bookmark_sync_pair" {
		var receipts, lost int64
		for _, p := range t.pairs {
			if p.receipt {
				receipts++
				if p.deleted {
					lost++
				}
			}
		}
		if t.target.QueryRow(t.ctx, "SELECT count(last_operation_result) FROM bookmark_sync_pair").Scan(&actual) != nil || actual+lost != receipts {
			return errors.New("回执数量校验失败")
		}
		fmt.Fprintf(&t.report, "同步回执 源=%d 导入=%d 跳过=%d（根目录已删除）\n", receipts, actual, lost)
	}
	return nil
}
