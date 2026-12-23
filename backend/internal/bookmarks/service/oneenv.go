package service

import (
	"context"
	"errors"
	"time"

	"github.com/FleyX/bookmark/internal/bookmarks/repository"
)

func readOneEnv(ctx context.Context, data []byte) ([]*entry, error) {
	var folders []*entry
	byID := make(map[int64]*entry)
	byName := make(map[string]*entry)

	err := repository.ReadOneEnv(ctx, data, func(row repository.OneEnvRow) error {
		n := &entry{added: importTime(row.Seconds)}
		n.Name, n.URL = row.Name, row.URL
		if row.Seconds == 0 {
			n.added = time.Now().UnixMilli()
		}
		if row.Folder {
			if byID[row.ID] != nil {
				return invalidRequest
			}
			// OneEnv can use multiple IDs for a single named category.
			if existing := byName[n.Name]; existing != nil {
				byID[row.ID] = existing
				return nil
			}
			byName[n.Name] = n
			n.Kind = 1
			byID[row.ID] = n
			folders = append(folders, n)
		} else {
			parent := byID[row.ID]
			if parent == nil {
				return invalidRequest
			}
			parent.children = append(parent.children, n)
		}
		return nil
	})
	if errors.Is(err, repository.ErrInvalidBackup) {
		return nil, invalidRequest
	}
	return folders, err
}
