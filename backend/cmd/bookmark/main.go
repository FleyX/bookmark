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
	"github.com/FleyX/bookmark/cmd/bookmark/wiring"
	"github.com/FleyX/bookmark/internal/api"
	"github.com/FleyX/bookmark/internal/postgres"
	"github.com/FleyX/bookmark/internal/site"
	sitehandler "github.com/FleyX/bookmark/internal/site/handler"
	siteremote "github.com/FleyX/bookmark/internal/site/remote"
	siterepo "github.com/FleyX/bookmark/internal/site/repository"
	"github.com/FleyX/bookmark/internal/siteicons"
	iconhandler "github.com/FleyX/bookmark/internal/siteicons/handler"
	iconremote "github.com/FleyX/bookmark/internal/siteicons/remote"
	iconrepo "github.com/FleyX/bookmark/internal/siteicons/repository"
	synchandler "github.com/FleyX/bookmark/internal/sync/handler"
	"github.com/jackc/pgx/v5"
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
	accountHandler, err := newAccounts(db)
	if err != nil {
		return err
	}
	if err := accountHandler.Initialize(startup, os.Getenv("INITIAL_ADMIN_PASSWORD")); err != nil {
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
	files, err := siterepo.OpenFiles(dir)
	if err != nil {
		return err
	}
	defer files.Close()
	accountHandler.Files = files
	host, configured := os.LookupEnv("BOOKMARK_BING_HOST")
	if !configured {
		host = "https://cn.bing.com"
	}
	store := siterepo.Site{Pool: db}
	activity := site.NewActivity(store)
	worker := siteicons.Worker{
		Queue:       iconrepo.Queue{Pool: db},
		Transaction: postgres.NewTransaction(db, func(tx pgx.Tx) siteicons.Writer { return iconrepo.Writer{Tx: tx} }),
		Cache:       iconrepo.Cache{Root: files},
		Downloader:  iconremote.NewClient(os.Getenv("BOOKMARK_ICON_ALLOW_PRIVATE") == "true"),
	}
	jobs, stopJobs := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Go(func() { accountHandler.Cleanup(jobs, files) })
	if host != "" {
		background := site.BackgroundJob{Fetch: siteremote.Background(host), Save: siterepo.Files{Root: files}.SaveBackground}
		wg.Go(func() { background.Run(jobs) })
	}
	wg.Go(func() { activity.Run(jobs) })
	wg.Go(func() { worker.Run(jobs) })
	defer func() {
		stopJobs()
		wg.Wait()
		activity.Flush()
	}()
	mux.HandleFunc("GET "+siteicons.Default, iconhandler.ServeDefault)
	mux.Handle("GET /files/public/", sitehandler.Public(files))
	mux.Handle("/bookmark/api/", api.API{
		Log:           log.Default(),
		PluginVersion: release.PluginVersion,
		Activity:      activity,
		Accounts:      accountHandler,
		Preferences:   newPreferences(db).Handle,
		Feedback:      newFeedback(db).Submit,
		Bookmarks:     wiring.Bookmarks(db),
		Sync:          synchandler.Handler{Service: wiring.Sync(db)}.Handle,
		GlobalConfig:  store.GlobalConfig,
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
