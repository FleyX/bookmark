package repository

import (
	"errors"
	"fmt"
	"io"
	"os"
	"time"
)

func OpenFiles(dir string) (*os.Root, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	for _, name := range []string{"files", "public"} {
		if err := root.Mkdir(name, 0755); err != nil && !errors.Is(err, os.ErrExist) {
			root.Close()
			return nil, err
		}
		info, err := root.Lstat(name)
		if err != nil || !info.IsDir() {
			root.Close()
			return nil, errors.New("上传路径 files/public 必须为真实目录")
		}
		next, err := root.OpenRoot(name)
		root.Close()
		if err != nil {
			return nil, err
		}
		root = next
	}
	return root, nil
}

func (files Files) SaveBackground(img io.Reader) error {
	root := files.Root
	tmp := fmt.Sprintf(".bing-%d", time.Now().UnixNano())
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	const limit = 16 << 20
	n, err := io.Copy(f, io.LimitReader(img, limit+1))
	closeErr := f.Close()
	if err != nil || closeErr != nil || n == 0 || n > limit {
		return errors.New("背景下载失败")
	}
	return root.Rename(tmp, "bing.jpg")
}

type Files struct{ Root *os.Root }
