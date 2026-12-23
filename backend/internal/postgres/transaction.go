package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NewTransaction binds the dependencies of one use case to the same transaction.
// The service supplies the work and sees only T. Neither T nor its dependencies
// may be retained after work returns.
func NewTransaction[T any](db *pgxpool.Pool, bind func(pgx.Tx) T) func(context.Context, func(T) error) error {
	return NewTransactionWithOptions(db, pgx.TxOptions{}, bind)
}

// NewTransactionWithOptions preserves explicit isolation and access modes
// for operations whose consistency depends on them.
func NewTransactionWithOptions[T any](db *pgxpool.Pool, options pgx.TxOptions, bind func(pgx.Tx) T) func(context.Context, func(T) error) error {
	return func(ctx context.Context, work func(T) error) error {
		return pgx.BeginTxFunc(ctx, db, options, func(tx pgx.Tx) error {
			return work(bind(tx))
		})
	}
}
