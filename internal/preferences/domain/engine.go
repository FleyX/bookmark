package domain

import (
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf16"

	"github.com/FleyX/bookmark/internal/apperr"
)

type Engine struct {
	ID      int64
	UserID  int64
	Checked int
	Name    string
	URL     string
	Icon    string
}

var hostname = regexp.MustCompile(`(?i)^([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)*[a-z0-9]([a-z0-9-]*[a-z0-9])?\.?$`)
var invalidURI = regexp.MustCompile(`[\s<>"{}|\\^]`)

// Java String.length counts UTF-16 units, including two for supplementary characters.
func exceedsUnits(s string, limit int) bool {
	for _, r := range s {
		limit -= utf16.RuneLen(r)
		if limit < 0 {
			return true
		}
	}
	return false
}

func (e Engine) Validate() error {
	if strings.TrimSpace(e.Icon) == "" || strings.TrimSpace(e.Name) == "" || strings.TrimSpace(e.URL) == "" {
		return apperr.Rule("请填写完整")
	}
	if exceedsUnits(e.Name, 20) || exceedsUnits(e.Icon, 20) || exceedsUnits(e.URL, 500) {
		return apperr.Rule("名称、图标最多20个字符，路径最多500个字符")
	}
	if !strings.Contains(e.URL, "%s") {
		return apperr.Rule("路径中必须包含%s")
	}
	raw := strings.ReplaceAll(e.URL, "%s", "query")
	u, err := url.Parse(raw)
	if err == nil && (u.Scheme == "http" || u.Scheme == "https") && !invalidURI.MatchString(raw) && (hostname.MatchString(u.Hostname()) || validIP(u.Hostname())) {
		if _, err := url.QueryUnescape(u.RawQuery); err == nil {
			return nil
		}
	}
	return apperr.Rule("请填写有效的网页搜索地址")
}

func validIP(host string) bool {
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Zone() == "" && !strings.Contains(host, "%")
}

const MissingEngine = apperr.Rule("搜索引擎不存在或已删除")

func (e Engine) CanDelete() error {
	if e.Checked == 1 {
		return apperr.Rule("默认搜索引擎无法删除")
	}
	return nil
}

func Defaults() []Engine {
	return []Engine{
		{Checked: 1, Name: "百度", URL: "https://www.baidu.com/s?ie=UTF-8&wd=%s", Icon: "icon-baidu"},
		{Name: "必应", URL: "https://www.bing.com/search?q=%s", Icon: "icon-bing"},
		{Name: "谷歌", URL: "https://www.google.com/search?q=%s", Icon: "icon-google"},
	}
}
