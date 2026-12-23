package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/FleyX/bookmark"
	"github.com/FleyX/bookmark/internal/api"
	"github.com/FleyX/bookmark/internal/bookmarks"
	"github.com/FleyX/bookmark/internal/postgres"
	"github.com/FleyX/bookmark/internal/site"
	"github.com/FleyX/bookmark/internal/siteicons"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, args []string) error {
	release, err := bookmark.ReleaseVersion()
	if err != nil {
		return err
	}
	if len(args) != 0 {
		return runCommand(ctx, args, release)
	}
	return serve(ctx, release)
}

func serve(ctx context.Context, release bookmark.Release) error {
	mux := http.NewServeMux()
	if err := registerWeb(mux, release); err != nil {
		return err
	}
	startup, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	db, err := postgres.Open(startup, os.Getenv("BOOKMARK_DATABASE_URL"))
	if err != nil {
		return err
	}
	defer db.Close()
	if err := postgres.Initialize(startup, db); err != nil {
		return err
	}
	accountService, err := newAccounts(db)
	if err != nil {
		return err
	}
	if err := accountService.Initialize(startup, os.Getenv("INITIAL_ADMIN_PASSWORD")); err != nil {
		return err
	}
	cancel()

	addr := os.Getenv("BOOKMARK_LISTEN")
	if addr == "" {
		addr = "127.0.0.1:18088"
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer listener.Close()
	dir := os.Getenv("BOOKMARK_FILE_SAVE_PATH")
	if dir == "" {
		dir = "storage/uploads"
	}
	files, err := site.OpenFiles(dir)
	if err != nil {
		return err
	}
	defer files.Close()
	host, configured := os.LookupEnv("BOOKMARK_BING_HOST")
	if !configured {
		host = "https://cn.bing.com"
	}
	activity := new(site.Activity)
	jobs, stopJobs := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Go(func() { accountService.Cleanup(jobs, files) })
	wg.Go(func() { site.RunBackground(jobs, files, host) })
	wg.Go(func() { activity.Run(jobs, db) })
	wg.Go(func() { siteicons.Run(jobs, db, files, os.Getenv("BOOKMARK_ICON_ALLOW_PRIVATE") == "true") })
	defer func() {
		stopJobs()
		wg.Wait()
		activity.Flush(db)
	}()
	mux.HandleFunc("GET "+siteicons.Default, siteicons.ServeDefault)
	mux.Handle("GET /files/public/", site.Public(files))
	mux.Handle("/bookmark/api/", api.API{
		Log:           log.Default(),
		PluginVersion: release.PluginVersion,
		Files:         files,
		Activity:      activity,
		Accounts:      accountService,
		Preferences:   newPreferences(db).Handle,
		Feedback:      newFeedback(db).Submit,
		Bookmarks:     bookmarks.NewService(db),
		GlobalConfig: func(ctx context.Context) (map[string]string, error) {
			return postgres.GlobalConfig(ctx, db)
		},
	})
	server := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	log.Printf("已监听 http://%s", listener.Addr())
	select {
	case err := <-done:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
		timeout, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if err := server.Shutdown(timeout); err != nil {
			_ = server.Close()
			return err
		}
		return nil
	}
}
