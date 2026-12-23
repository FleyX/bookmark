// Package bookmarks temporarily wires the tree service to the legacy sync
// session. When sync moves out, move this wiring to the composition root,
// bind its pruning service in bindTree, and remove the compatibility aliases.
package bookmarks

import (
	"context"

	"github.com/FleyX/bookmark/internal/apperr"
	"github.com/FleyX/bookmark/internal/bookmarks/domain"
	"github.com/FleyX/bookmark/internal/bookmarks/repository"
	"github.com/FleyX/bookmark/internal/bookmarks/service"
	"github.com/FleyX/bookmark/internal/postgres"
	"github.com/FleyX/bookmark/internal/siteicons"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	*service.Service
	within func(context.Context, func(pgx.Tx) error) error
}

func bindTree(tx pgx.Tx) service.Transaction {
	return service.Bind(repository.New(tx), func(ctx context.Context, owner, id int64, path string) error {
		return pruneMovedMappings(ctx, tx, owner, id, path)
	})
}

func NewService(db *pgxpool.Pool) *Service {
	snapshot := func(ctx context.Context, work func(repository.Store) error) error {
		return pgx.BeginTxFunc(ctx, db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			return work(repository.New(tx))
		})
	}
	return &Service{
		Service: service.New(repository.New(db), postgres.NewTransaction(db, bindTree), snapshot,
			service.Icons{Inline: siteicons.Inline, Display: siteicons.Display}),
		within: postgres.NewTransaction(db, func(tx pgx.Tx) pgx.Tx { return tx }),
	}
}

// Compatibility for migration, site icon integration tests and legacy sync.
func SearchKey(name, url string) string { return service.SearchKey(name, url) }

type Error = apperr.Rule
type Node = service.Node
type Input = service.Input
type Move = service.Move
type Deletion = service.Deletion
type Snapshot = service.Snapshot

const (
	staleNode      = domain.StaleNode
	staleFolder    = domain.StaleFolder
	invalidRequest = domain.InvalidRequest
)
