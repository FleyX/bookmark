package service

import (
	"github.com/FleyX/bookmark/internal/bookmarks/domain"
	"github.com/mozillazg/go-pinyin"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

func SearchKey(name, url string) string {
	return domain.SearchKey(name, cases.Lower(language.Und).String(name), url, func(r rune) []string {
		return pinyin.SinglePinyin(r, pinyin.Args{})
	})
}
