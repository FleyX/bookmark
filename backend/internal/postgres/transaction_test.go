package postgres_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/FleyX/bookmark/internal/postgres"
	"github.com/FleyX/bookmark/internal/postgres/testdata/pairing"
	"github.com/FleyX/bookmark/internal/postgres/testdata/tree"
	"github.com/jackc/pgx/v5"
)

// Only the composition root sees the driver. The use case consumes two
// transaction-bound operations from independent fixture modules.
type operations struct {
	createFolder func(context.Context, int64) (int64, error)
	pair         func(context.Context, int64, int64) error
}

func TestSharedTransaction(t *testing.T) {
	dsn := os.Getenv("BOOKMARK_TEST_TRANSACTION_DB")
	if dsn == "" {
		t.Skip("run backend/scripts/verify-go-postgres.sh")
	}
	if !strings.HasPrefix(dsn, "postgres://postgres:local-only@127.0.0.1:") {
		t.Fatal("requires matrix container")
	}
	ctx := t.Context()
	db, err := postgres.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var owner int64
	if err := db.QueryRow(ctx, `INSERT INTO users(username,email,create_time,last_login_time)
 VALUES ('testtransaction','tx@test.invalid',0,0) RETURNING user_id`).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	defer db.Exec(ctx, "DELETE FROM users WHERE user_id=$1", owner)
	within := postgres.NewTransaction(db, func(tx pgx.Tx) operations {
		return operations{tree.Tree{Tx: tx}.CreateFolder, pairing.Sync{Tx: tx}.Pair}
	})
	check := func(want int) {
		t.Helper()
		var folders, pairs int
		err := db.QueryRow(ctx, `SELECT (SELECT count(*) FROM bookmark WHERE user_id=$1),
 (SELECT count(*) FROM bookmark_sync_pair WHERE user_id=$1)`, owner).Scan(&folders, &pairs)
		if err != nil || folders != want || pairs != want {
			t.Fatalf("want %d each, folders=%d pairs=%d err=%v", want, folders, pairs, err)
		}
	}
	abort := errors.New("receipt failed after both writes")
	createAndPair := func(lastStep error) error {
		return within(ctx, func(ops operations) error {
			folder, err := ops.createFolder(ctx, owner)
			if err != nil {
				return err
			}
			if err := ops.pair(ctx, owner, folder); err != nil {
				return err
			}
			check(0) // A different connection cannot observe either write.
			return lastStep
		})
	}
	if err := createAndPair(abort); !errors.Is(err, abort) {
		t.Fatal(err)
	}
	check(0)
	if err := createAndPair(nil); err != nil {
		t.Fatal(err)
	}
	check(1)
}
