package accounts

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"time"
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
