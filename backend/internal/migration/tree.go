package migration

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	bookmarks "github.com/FleyX/bookmark/internal/bookmarks/service"
)

type node struct {
	owner          int64
	folder         bool
	path           string
	parent         int64
	resolved       string
	done, visiting bool
}

func (t *transfer) planTree() (map[int64]int64, error) {
	folders := map[int64]int64{}
	ids := slices.Sorted(maps.Keys(t.nodes))
	// Inspect all path components before allocating IDs. Even a missing
	// ancestor must not hide a cross-account reference further up the path.
	for _, id := range ids {
		n := t.nodes[id]
		if n.path == "" {
			continue
		}
		if n.path[0] != '.' {
			return nil, invalid
		}
		seen := map[int64]bool{id: true}
		for _, part := range strings.Split(n.path[1:], ".") {
			p, err := strconv.ParseInt(part, 10, 32)
			if err != nil || strconv.FormatInt(p, 10) != part || seen[p] || !t.reference(n.owner, p) {
				return nil, conflict
			}
			seen[p] = true
			n.parent = p
		}
	}
	var resolve func(*node, int) error
	resolve = func(n *node, depth int) error {
		if n.done {
			return nil
		}
		if n.visiting || depth > 250 {
			return errors.New("目录循环或层级过深")
		}
		n.visiting = true
		if n.parent != 0 {
			p := t.nodes[n.parent]
			if p != nil && p.folder {
				if err := resolve(p, depth+1); err != nil {
					return err
				}
				// A folder that moved independently is not evidence that its
				// old children should enter its new sync scope.
				suffix := "." + strconv.FormatInt(n.parent, 10)
				if n.path == p.path+suffix {
					n.resolved = p.resolved + suffix
				}
			}
			if n.resolved == "" {
				if folders[n.owner] == 0 {
					folders[n.owner] = t.next["bookmark"]
					t.next["bookmark"]++
				}
				n.resolved = "." + strconv.FormatInt(folders[n.owner], 10)
			}
		}
		if len(n.resolved) > 500 {
			return errors.New("恢复后的目录路径过长")
		}
		n.done = true
		return nil
	}
	for _, id := range ids {
		if err := resolve(t.nodes[id], 0); err != nil {
			return nil, err
		}
	}
	return folders, nil
}

func (t *transfer) recoverTree() error {
	folders, err := t.planTree()
	if err != nil {
		return fmt.Errorf("书签路径校验失败：%w", err)
	}
	for _, owner := range slices.Sorted(maps.Keys(folders)) {
		id := folders[owner]
		_, err := t.target.Exec(t.ctx, `INSERT INTO bookmark(bookmark_id,user_id,path,type,name,url,sort,search_key,add_time,create_time)
        SELECT $1,$2,'',1,'迁移恢复','',COALESCE(max(sort),0)+1,$3,$4,$4 FROM bookmark WHERE user_id=$2 AND path=''`, id, owner, bookmarks.SearchKey("迁移恢复", ""), time.Now().UnixMilli())
		if err != nil {
			return errors.New("无法创建迁移恢复目录")
		}
		fmt.Fprintf(&t.report, "新增迁移恢复目录 账号=%d 目录=%d\n", owner, id)
	}
	var ids []int64
	var paths []string
	for _, id := range slices.Sorted(maps.Keys(t.nodes)) {
		n := t.nodes[id]
		if n.path == n.resolved {
			continue
		}
		ids = append(ids, id)
		paths = append(paths, n.resolved)
		fmt.Fprintf(&t.report, "恢复条目 账号=%d ID=%d 路径=%s → %s\n", n.owner, id, n.path, n.resolved)
	}
	if len(ids) > 0 {
		// A cached web snapshot must not hide recovered subtrees. Keep
		// unchanged owners' versions for cross-database operation replay.
		owners := slices.Collect(maps.Keys(folders))
		changed, err := t.target.Exec(t.ctx, "UPDATE users SET version=version+1 WHERE user_id=ANY($1)", owners)
		if err != nil || changed.RowsAffected() != int64(len(owners)) {
			return errors.New("恢复账号书签版本更新失败")
		}
		tag, err := t.target.Exec(t.ctx, `UPDATE bookmark b SET path=p.path FROM unnest($1::bigint[],$2::text[]) p(id,path) WHERE b.bookmark_id=p.id`, ids, paths)
		if err != nil || tag.RowsAffected() != int64(len(ids)) {
			return errors.New("恢复条目数量异常")
		}
	}
	var total int
	if t.target.QueryRow(t.ctx, "SELECT count(*) FROM bookmark").Scan(&total) != nil || total != len(t.nodes)+len(folders) {
		return errors.New("书签总数异常")
	}
	fmt.Fprintf(&t.report, "原有书签和目录=%d 恢复条目=%d 新增目录=%d 目标总计=%d\n", len(t.nodes), len(ids), len(folders), total)
	return nil
}
