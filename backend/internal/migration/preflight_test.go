package migration

import (
	"database/sql"
	"strconv"
	"strings"
	"testing"
)

func validHistory() []entry {
	var history []entry
	for i := 1; i <= 33; i++ {
		_, description, _ := strings.Cut(scripts[i].name, "__")
		history = append(history, entry{
			description: strings.TrimSuffix(description, ".sql"),
			rank:        i, version: strconv.Itoa(i), kind: "SQL", script: scripts[i].name,
			checksum: sql.NullInt32{Int32: scripts[i].checksum, Valid: true}, success: true,
		})
	}
	return history
}

func TestFlywayHistory(t *testing.T) {
	h := validHistory()
	if err := validateHistory(h); err != nil {
		t.Fatal(err)
	}
	h[0] = entry{rank: 1, version: "1", kind: "BASELINE", script: "<< Flyway Baseline >>", success: true}
	if err := validateHistory(h); err != nil {
		t.Fatal(err)
	}
}

func TestInvalidHistory(t *testing.T) {
	for name, change := range map[string]func([]entry) []entry{
		"empty":         func(h []entry) []entry { return nil },
		"V32":           func(h []entry) []entry { return h[:32] },
		"newer":         func(h []entry) []entry { return append(h, entry{rank: 34, version: "34", success: true}) },
		"failed":        func(h []entry) []entry { h[1].success = false; return h },
		"gap":           func(h []entry) []entry { return append(h[:4], h[5:]...) },
		"duplicate":     func(h []entry) []entry { h[3].version = "3"; return h },
		"order":         func(h []entry) []entry { h[4].rank = 6; return h },
		"unknown":       func(h []entry) []entry { h[4].version = "secret"; return h },
		"baseline":      func(h []entry) []entry { h[32].kind = "BASELINE"; h[32].checksum.Valid = false; return h },
		"description":   func(h []entry) []entry { h[1].description = "secret"; return h },
		"script":        func(h []entry) []entry { h[32].script = "secret"; return h },
		"checksum":      func(h []entry) []entry { h[32].checksum.Int32++; return h },
		"null checksum": func(h []entry) []entry { h[10].checksum.Valid = false; return h },
	} {
		t.Run(name, func(t *testing.T) {
			err := validateHistory(change(validHistory()))
			if err == nil || strings.Contains(err.Error(), "secret") {
				t.Fatal("expected sanitized rejection")
			}
		})
	}
}
