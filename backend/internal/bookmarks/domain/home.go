package domain

import "github.com/FleyX/bookmark/internal/apperr"

type Pin struct {
	ID         int64
	Owner      int64
	BookmarkID int64
	Sort       int64
	Created    int64
}

type HomeItem struct {
	ID         *int64
	BookmarkID int64
	Name       string
	URL        string
	Icon       string
}

type PinState struct {
	Valid, Duplicate bool
	Count            int
	NextSort         int64
}

func (p PinState) Check() error {
	switch {
	case !p.Valid:
		return apperr.Rule("书签不存在或无法固定")
	case p.Duplicate:
		return apperr.Rule("书签已固定")
	case p.Count >= 20:
		return apperr.Rule("最多固定20个书签")
	}
	return nil
}
