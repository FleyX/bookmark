package siteicons

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const workers = 4

type task struct {
	id, owner int64
	target    string
}

type service struct {
	db     *pgxpool.Pool
	files  *os.Root
	client *http.Client
}

func Run(ctx context.Context, db *pgxpool.Pool, files *os.Root, allowPrivate bool) {
	var dialer net.Dialer
	n := network{allowPrivate, net.DefaultResolver.LookupNetIP, dialer.DialContext}
	s := service{db, files, n.client()}
	for ctx.Err() == nil {
		count, err := s.batch(ctx)
		if err != nil && ctx.Err() == nil {
			log.Print("网站图标任务处理失败，稍后重试")
		}
		if err == nil && count > 0 {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

// Fetch once per authority per batch. The queue lives in PostgreSQL, so a
// restart needs no replay and large imports never create unbounded goroutines.
func (s service) batch(ctx context.Context) (int, error) {
	rows, err := s.db.Query(ctx, `SELECT b.bookmark_id,b.user_id,b.url FROM bookmark b
 JOIN users u ON u.user_id=b.user_id WHERE b.icon_pending AND u.status=1
 ORDER BY b.bookmark_id LIMIT 64`)
	if err != nil {
		return 0, err
	}
	tasks, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (task, error) {
		var t task
		err := row.Scan(&t.id, &t.owner, &t.target)
		return t, err
	})
	if err != nil || len(tasks) == 0 {
		return 0, err
	}
	groups := map[string][]task{}
	for _, t := range tasks {
		key := ""
		if u, err := url.Parse(t.target); err == nil && validURL(u) {
			key = strings.ToLower(u.Host)
		}
		groups[key] = append(groups[key], t)
	}
	queue := make(chan string, len(groups))
	for host := range groups {
		queue <- host
	}
	close(queue)
	var wg sync.WaitGroup
	failures := make(chan error, workers)
	for range min(workers, len(groups)) {
		wg.Go(func() {
			for host := range queue {
				group := groups[host]
				icon := ""
				if host != "" {
					icon = s.icon(ctx, host, group[0].target)
				}
				owners := make(map[int64][]task)
				for _, t := range group {
					owners[t.owner] = append(owners[t.owner], t)
				}
				for owner, items := range owners {
					if err := s.finish(ctx, owner, items, icon); err != nil {
						failures <- err
						return
					}
				}
			}
		})
	}
	wg.Wait()
	close(failures)
	return len(tasks), <-failures
}

func (s service) icon(ctx context.Context, host, target string) string {
	name := fmt.Sprintf("site-icons/%x.png", sha256.Sum256([]byte(host)))
	path := "/files/public/" + name
	if stat, err := s.files.Stat(name); err == nil && stat.Mode().IsRegular() && stat.Size() > 0 {
		return path
	}
	u, _ := url.Parse(target)
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	data := discover(ctx, s.client, u)
	if len(data) == 0 || s.files.MkdirAll("site-icons", 0755) != nil {
		return ""
	}
	tmp := fmt.Sprintf("site-icons/.download-%d", time.Now().UnixNano())
	f, err := s.files.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return ""
	}
	defer s.files.Remove(tmp)
	_, err = f.Write(data)
	if closeErr := f.Close(); err != nil || closeErr != nil {
		return ""
	}
	if s.files.Rename(tmp, name) != nil {
		return ""
	}
	return path
}

// Lock in the same order as other tree writers. Never hold a database
// connection while waiting on a remote host.
func (s service) finish(ctx context.Context, owner int64, items []task, icon string) error {
	ids := make([]int64, len(items))
	urls := make([]string, len(items))
	for i, t := range items {
		ids[i], urls[i] = t.id, t.target
	}
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "SELECT FROM users WHERE user_id=$1 AND status=1 FOR UPDATE", owner)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		tag, err = tx.Exec(ctx, `UPDATE bookmark b SET icon=$4,icon_pending=false
 FROM unnest($2::bigint[],$3::text[]) AS expected(id,target)
 WHERE b.user_id=$1 AND b.bookmark_id=expected.id AND b.url=expected.target
 AND b.type=0 AND b.icon='' AND b.icon_pending`, owner, ids, urls, icon)
		if err != nil || tag.RowsAffected() == 0 || icon == "" {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE users SET version=version+1 WHERE user_id=$1", owner)
		return err
	})
}
