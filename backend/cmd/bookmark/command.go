package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/FleyX/bookmark"
	"github.com/FleyX/bookmark/internal/migration"
	"golang.org/x/term"
)

const usage = "用法：bookmark migrate {preflight|transfer} --mysql-host 地址 --mysql-port 端口 --mysql-database 库名 --mysql-user 账号（密码由终端或 BOOKMARK_MYSQL_PASSWORD 提供）"

func parseSource(args []string) (migration.Source, error) {
	var src migration.Source
	if len(args) < 2 || args[0] != "migrate" || (args[1] != "preflight" && args[1] != "transfer") {
		return src, errors.New(usage)
	}
	flags := flag.NewFlagSet(args[1], flag.ContinueOnError)
	flags.SetOutput(io.Discard) // flag errors can contain the supplied credentials.
	flags.StringVar(&src.Host, "mysql-host", "", "")
	flags.IntVar(&src.Port, "mysql-port", 0, "")
	flags.StringVar(&src.Database, "mysql-database", "", "")
	flags.StringVar(&src.User, "mysql-user", "", "")
	if flags.Parse(args[2:]) != nil || flags.NArg() != 0 || strings.TrimSpace(src.Host) == "" ||
		strings.TrimSpace(src.Database) == "" || strings.TrimSpace(src.User) == "" || src.Port < 1 || src.Port > 65535 {
		return migration.Source{}, errors.New(usage)
	}
	return src, nil
}

func runCommand(ctx context.Context, args []string, release bookmark.Release) error {
	if len(args) == 1 && args[0] == "healthcheck" {
		return healthcheck(ctx, "http://127.0.0.1:8080")
	}
	src, err := parseSource(args)
	if err != nil {
		return err
	}
	if release.AppVersion != "2.0.0" {
		return errors.New("存量站点迁移仅允许网页版版本号恰为 2.0.0 的程序")
	}
	src.Password, err = mysqlPassword(ctx)
	if err != nil {
		return err
	}
	if args[1] == "transfer" {
		return migration.Transfer(ctx, src, os.Getenv("BOOKMARK_DATABASE_URL"), release, os.Stdout)
	}
	timeout, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := migration.Preflight(timeout, src, os.Getenv("BOOKMARK_DATABASE_URL")); err != nil {
		return err
	}
	fmt.Println("迁移预检通过（网页版 2.0.0，MySQL V33，PostgreSQL 16 或更高版本且为空）。未执行迁移，未启动服务。")
	return nil
}

func mysqlPassword(ctx context.Context) (string, error) {
	if password, ok := os.LookupEnv("BOOKMARK_MYSQL_PASSWORD"); ok {
		return password, nil
	}
	fd := int(os.Stdin.Fd())
	state, err := term.GetState(fd)
	if err != nil {
		return "", errors.New("请在终端输入密码或设置 BOOKMARK_MYSQL_PASSWORD")
	}
	fmt.Fprint(os.Stderr, "MySQL 密码：")
	defer fmt.Fprintln(os.Stderr)
	defer term.Restore(fd, state)
	// main intercepts SIGINT. Restore echo even if a read is still blocked.
	result := make(chan []byte, 1)
	go func() {
		password, err := term.ReadPassword(fd)
		if err != nil {
			close(result)
			return
		}
		result <- password
	}()
	select {
	case password, ok := <-result:
		if !ok {
			return "", errors.New("无法读取 MySQL 密码")
		}
		return string(password), nil
	case <-ctx.Done():
		return "", errors.New("已取消迁移命令")
	}
}
