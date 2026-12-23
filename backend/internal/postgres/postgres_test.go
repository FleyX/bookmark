package postgres

import (
	"context"
	"strings"
	"testing"
)

func TestVersionFloor(t *testing.T) {
	for _, number := range []int{150019, 160000, 170004, 180000, 190000, 200000} {
		if (checkVersion(number) != nil) != (number < 160000) {
			t.Errorf("unexpected PostgreSQL version check: %d", number)
		}
	}
}

func TestInvalidDSN(t *testing.T) {
	for _, dsn := range []string{"", "postgres://user:secret@localhost:bad/db"} {
		if _, err := Open(context.Background(), dsn); err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatal("invalid DSN must fail without leaking credentials")
		}
	}
}
