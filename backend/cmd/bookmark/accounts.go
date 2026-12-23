package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/FleyX/bookmark/internal/accounts/handler"
	"github.com/FleyX/bookmark/internal/accounts/remote"
	"github.com/FleyX/bookmark/internal/accounts/repository"
	accounts "github.com/FleyX/bookmark/internal/accounts/service"
	"github.com/FleyX/bookmark/internal/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func newAccounts(db *pgxpool.Pool) (*handler.Handler, error) {
	github, err := newGitHub()
	if err != nil {
		return nil, err
	}
	return newAccountHandler(db, github), nil
}

func newGitHub() (remote.GitHub, error) {
	github := remote.GitHub{ClientID: os.Getenv("GITHUB_CLIENT_ID"), Secret: os.Getenv("GITHUB_SECRET")}
	host, port := strings.TrimSpace(os.Getenv("PROXY_IP")), strings.TrimSpace(os.Getenv("PROXY_PORT"))
	if host != "" && port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return remote.GitHub{}, errors.New("PROXY_PORT 必须为 1 至 65535 的整数")
		}
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.Proxy = http.ProxyURL(&url.URL{Scheme: "http", Host: net.JoinHostPort(host, port)})
		github.Transport = transport
		github.ProxyEnabled = true
	}
	return github, nil
}

func newAccountHandler(db *pgxpool.Pool, github remote.GitHub) *handler.Handler {
	mail := remote.SMTP{Host: os.Getenv("SMTP_HOST"), Port: os.Getenv("SMTP_PORT"), Username: os.Getenv("SMTP_USERNAME"), Password: os.Getenv("SMTP_PASSWORD")}
	bind := func(tx pgx.Tx) accounts.Tx {
		return accounts.Tx{Accounts: repository.New(tx), InitializePreferences: func(ctx context.Context, id int64) error {
			return initializePreferences(ctx, tx, id)
		}}
	}
	transactions := accounts.Transactions{
		Write:         postgres.NewTransaction(db, bind),
		ReadSnapshot:  postgres.NewTransactionWithOptions(db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, bind),
		ReadCommitted: postgres.NewTransactionWithOptions(db, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, bind),
	}

	s := accounts.New(repository.New(db), transactions, accounts.Config{
		Secret: []byte(os.Getenv("JWT_SECRET")), Host: os.Getenv("BOOKMARK_HOST"), Mail: mail.Send, GitHub: github.Lookup,
	})
	return &handler.Handler{Service: s, GitHubClientID: github.ClientID, ProxyEnabled: github.ProxyEnabled}
}
