package main

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/FleyX/bookmark/internal/accounts"
	"github.com/jackc/pgx/v5/pgxpool"
)

func newAccounts(db *pgxpool.Pool) (*accounts.Service, error) {
	github := accounts.GitHub{ClientID: os.Getenv("GITHUB_CLIENT_ID"), Secret: os.Getenv("GITHUB_SECRET")}
	host, port := strings.TrimSpace(os.Getenv("PROXY_IP")), strings.TrimSpace(os.Getenv("PROXY_PORT"))
	if host != "" && port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return nil, errors.New("PROXY_PORT 必须为 1 至 65535 的整数")
		}
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.Proxy = http.ProxyURL(&url.URL{Scheme: "http", Host: net.JoinHostPort(host, port)})
		github.Transport = transport
		github.ProxyEnabled = true
	}
	mail := accounts.SMTP{Host: os.Getenv("SMTP_HOST"), Port: os.Getenv("SMTP_PORT"), Username: os.Getenv("SMTP_USERNAME"), Password: os.Getenv("SMTP_PASSWORD")}
	return &accounts.Service{
		InitializePreferences: initializePreferences,
		DB:                    db, Secret: []byte(os.Getenv("JWT_SECRET")), Host: os.Getenv("BOOKMARK_HOST"), Mail: mail.Send,
		GitHub: github,
	}, nil
}
