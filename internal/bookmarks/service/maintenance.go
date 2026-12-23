package service

import (
	"context"

	"github.com/FleyX/bookmark/internal/bookmarks/domain"
)

// A personal request always uses the authenticated owner. Site-wide
// cleanup includes disabled accounts.
func (s Service) ProblemPaths(ctx context.Context, owner *int64, remove bool) (map[int64][]string, error) {
	check := domain.PathCheck{Problems: make(map[int64][]string)}
	err := s.within(ctx, func(tx Transaction) error {
		var ids []int64
		if remove {
			var err error
			ids, err = tx.store.MaintenanceOwners(ctx, owner)
			if err != nil || len(ids) == 0 {
				return err
			}
		} else if owner != nil {
			ids = []int64{*owner}
		}
		if err := tx.store.WalkPaths(ctx, ids, check.Visit); err != nil {
			return err
		}
		if remove {
			for _, user := range ids {
				if paths := check.Problems[user]; len(paths) > 0 {
					if err := tx.store.DeletePaths(ctx, user, paths); err != nil {
						return err
					}
					if err := tx.store.BumpVersion(ctx, user); err != nil {
						return err
					}
				}
			}
		}
		return nil
	})
	return check.Problems, err
}

func (s Service) RebuildSearch(ctx context.Context) error {
	return s.within(ctx, func(tx Transaction) error {
		owners, err := tx.store.MaintenanceOwners(ctx, nil)
		if err != nil {
			return err
		}
		var last int64
		for {
			batch, err := tx.store.SearchBatch(ctx, last, owners)
			if err != nil {
				return err
			}
			if len(batch) == 0 {
				break
			}
			ids, keys := make([]int64, len(batch)), make([]string, len(batch))
			for i, n := range batch {
				ids[i], keys[i] = n.ID, SearchKey(n.Name, n.URL)
				last = n.ID
			}
			if err := tx.store.SaveKeys(ctx, ids, keys); err != nil {
				return err
			}
		}
		// Java invalidates even empty or unchanged trees on a full rebuild.
		return tx.store.BumpVersions(ctx, owners)
	})
}
