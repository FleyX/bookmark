// Package wiring binds the bookmark and sync services to the application database.
package wiring

import (
	"context"

	"github.com/FleyX/bookmark/internal/bookmarks/repository"
	"github.com/FleyX/bookmark/internal/bookmarks/service"
	"github.com/FleyX/bookmark/internal/postgres"
	"github.com/FleyX/bookmark/internal/siteicons"
	syncrepo "github.com/FleyX/bookmark/internal/sync/repository"
	syncservice "github.com/FleyX/bookmark/internal/sync/service"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func bind(tx pgx.Tx) syncservice.Transaction {
	return syncservice.Bind(syncrepo.Store{Tx: tx}, func(prune service.PruneMappings) service.Transaction {
		return service.Bind(repository.New(tx), prune)
	})
}

func Bookmarks(db *pgxpool.Pool) *service.Service {
	snapshot := func(ctx context.Context, work func(repository.Store) error) error {
		return pgx.BeginTxFunc(ctx, db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			return work(repository.New(tx))
		})
	}
	within := postgres.NewTransaction(db, func(tx pgx.Tx) service.Transaction { return bind(tx).Tree })
	return service.New(repository.New(db), within, snapshot, service.Icons{Inline: siteicons.Inline, Display: siteicons.Display})
}

func Sync(db *pgxpool.Pool) *syncservice.Service {
	return syncservice.New(postgres.NewTransaction(db, bind))
}
