package accounts

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path"
	"regexp"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

var imageName = regexp.MustCompile(`(?i)^.+\.(png|jpe?g|gif|webp|bmp|ico|avif)$`)

func (s *Service) UpdateIcon(ctx context.Context, root *os.Root, id int64, name string, src io.Reader) (string, error) {
	const limit = 200 * 1024
	data, err := io.ReadAll(io.LimitReader(src, limit+1))
	if err != nil {
		return "", err
	}
	if len(data) > limit {
		return "", form("文件大小超过限制")
	}
	if len(data) == 0 || !imageName.MatchString(name) {
		return "", form("请选择有效的头像图片")
	}
	if err := root.MkdirAll("icon", 0755); err != nil {
		return "", err
	}
	for stamp := time.Now().UnixMilli(); ; stamp++ {
		file := fmt.Sprintf("icon/%d.%d%s", id, stamp, path.Ext(name))
		f, err := root.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.Write(data)
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		url := "/files/public/" + file
		if err == nil {
			tag, updateErr := s.DB.Exec(ctx, "UPDATE users SET icon=$2 WHERE user_id=$1 AND status=1", id, url)
			err = updateErr
			if err == nil && tag.RowsAffected() == 0 {
				err = ErrSession
			}
		}
		if err != nil {
			root.Remove(file)
			return "", err
		}
		return url, nil
	}
}

// Both Java and Go generate <userId>.<milliseconds>.<extension>. Only
// consider these names in the avatar directory, never a user-supplied URL.
var avatarName = regexp.MustCompile(`^([1-9][0-9]*)\.[0-9]+\.[^.]+$`)

// CleanupAvatars also runs at startup and on the periodic cleanup tick. A
// crash between unlinking and acknowledging a batch is safe to retry.
func (s *Service) CleanupAvatars(ctx context.Context, root *os.Root) {
	if err := s.cleanupAvatars(ctx, root); err != nil && ctx.Err() == nil {
		log.Print("清理已删除账号的头像失败，稍后重试")
	}
}

func (s *Service) cleanupAvatars(ctx context.Context, root *os.Root) error {
	rows, err := s.DB.Query(ctx, "SELECT user_id FROM pending_avatar_cleanup")
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil || len(ids) == 0 {
		return err
	}
	if err = removeAvatars(root, ids); err != nil {
		return err
	}
	_, err = s.DB.Exec(ctx, "DELETE FROM pending_avatar_cleanup WHERE user_id=ANY($1)", ids)
	return err
}

func removeAvatars(root *os.Root, ids []int64) error {
	info, err := root.Lstat("icon")
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("头像目录无效")
	}
	dir, err := root.Open("icon")
	if err != nil {
		return err
	}
	defer dir.Close()
	owners := make(map[string]bool, len(ids))
	for _, id := range ids {
		owners[strconv.FormatInt(id, 10)] = true
	}
	for {
		entries, err := dir.ReadDir(256)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		for _, entry := range entries {
			name := entry.Name()
			match := avatarName.FindStringSubmatch(name)
			if match == nil || !owners[match[1]] || !entry.Type().IsRegular() || !imageName.MatchString(name) {
				continue
			}
			if err := root.Remove("icon/" + name); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
}
