// Package siteicons discovers and validates website icons outside bookmark transactions.
package siteicons

import (
	"bytes"
	"context"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/FleyX/bookmark/internal/siteicons/domain"
	"golang.org/x/net/html"
)

const (
	maxPage  = 512 << 10
	maxIcon  = 1 << 20
	maxLinks = 6
	timeout  = 8 * time.Second
)

type Downloader interface {
	Download(context.Context, *url.URL, int64) ([]byte, *url.URL)
}

func candidates(page []byte, final *url.URL) []*url.URL {
	base := final
	var links []*url.URL
	tokens := html.NewTokenizer(bytes.NewReader(page))
	for len(links) < maxLinks {
		kind := tokens.Next()
		if kind == html.ErrorToken {
			break
		}
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		tag := tokens.Token()
		if tag.Data != "link" && tag.Data != "base" {
			continue
		}
		var href, rel string
		for _, a := range tag.Attr {
			switch a.Key {
			case "href":
				href = strings.TrimSpace(a.Val)
			case "rel":
				rel = strings.ToLower(a.Val)
			}
		}
		if href == "" {
			continue
		}
		u, err := base.Parse(href)
		if err != nil || !domain.ValidURL(u) {
			continue
		}
		if tag.Data == "base" {
			if base == final {
				base = u
			}
			continue
		}
		for _, r := range strings.Fields(rel) {
			if r == "icon" || r == "apple-touch-icon" || r == "apple-touch-icon-precomposed" {
				links = append(links, u)
				break
			}
		}
	}
	return append(links, final.ResolveReference(&url.URL{Path: "/favicon.ico"}))
}

func discover(ctx context.Context, c Downloader, u *url.URL) []byte {
	page, final := c.Download(ctx, u, maxPage)
	var tried []string
	for _, link := range candidates(page, final) {
		if ctx.Err() != nil {
			break
		}
		if slices.Contains(tried, link.String()) {
			continue
		}
		tried = append(tried, link.String())
		data, _ := c.Download(ctx, link, maxIcon)
		if result := normalize(data); result != nil {
			return result
		}
	}
	return nil
}
