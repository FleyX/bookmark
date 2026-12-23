package remote

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

func Background(host string) func(context.Context, string) (io.ReadCloser, error) {
	host = strings.TrimRight(host, "/")
	client := http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return func(ctx context.Context, route string) (io.ReadCloser, error) {
		req, err := http.NewRequestWithContext(ctx, "GET", host+route, nil)
		if err != nil {
			return nil, err
		}
		res, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		if res.StatusCode != 200 {
			res.Body.Close()
			return nil, fmt.Errorf("HTTP %d", res.StatusCode)
		}
		return res.Body, nil
	}
}
