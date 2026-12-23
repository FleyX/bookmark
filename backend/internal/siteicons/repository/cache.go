package repository

import (
	"crypto/sha256"
	"fmt"
	"os"
	"time"
)

type Cache struct{ Root *os.Root }

func nameFor(host string) string {
	return fmt.Sprintf("site-icons/%x.png", sha256.Sum256([]byte(host)))
}

func (c Cache) Lookup(host string) string {
	name := nameFor(host)
	path := "/files/public/" + name
	if stat, err := c.Root.Stat(name); err == nil && stat.Mode().IsRegular() && stat.Size() > 0 {
		return path
	}
	return ""
}

func (c Cache) Publish(host string, data []byte) (string, error) {
	if err := c.Root.MkdirAll("site-icons", 0755); err != nil {
		return "", err
	}
	name := nameFor(host)
	tmp := fmt.Sprintf("site-icons/.download-%d", time.Now().UnixNano())
	f, err := c.Root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return "", err
	}
	defer c.Root.Remove(tmp)
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	if err := c.Root.Rename(tmp, name); err != nil {
		return "", err
	}
	return "/files/public/" + name, nil
}
