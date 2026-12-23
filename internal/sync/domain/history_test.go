package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSyncHistory(t *testing.T) {
	pair := "10000000-0000-4000-8000-000000000001"
	profile := "10000000-0000-4000-8000-000000000002"
	op := "10000000-0000-4000-8000-000000000003"
	final := "10000000-0000-4000-8000-000000000004"
	at, id := int64(1001), int64(123)
	tree := []*SyncNode{{AppID: &id, Title: "历史", Children: []*SyncNode{}}}
	visit := func(n int64) bool { return n == id }
	history := History{PairID: pair, ProfileUUID: profile, ChromeRoot: "root"}
	if !history.Valid(visit) {
		t.Fatal("empty history")
	}
	history.OperationID = &op
	if history.Valid(visit) {
		t.Fatal("incomplete receipt")
	}
	check := func(r any, which string, want bool) {
		t.Helper()
		raw, _ := json.Marshal(r)
		s := string(raw)
		history.OperationID, history.AcceptedAt, history.Result = &which, &at, &s
		if history.Valid(visit) != want {
			t.Fatal("unexpected receipt validation")
		}
	}
	a := AcceptedOperation{op, Revision(tree, true), tree, at}
	check(a, op, true)
	if history.Valid(func(int64) bool { return false }) {
		t.Fatal("accepted a receipt with a foreign bookmark")
	}
	check(a, final, false)
	a.Tree = []*SyncNode{nil}
	check(a, op, false)
	a.Tree = []*SyncNode{{AppID: &id, Title: "改变", Children: []*SyncNode{}}}
	check(a, op, false)
	hash := strings.Repeat("a", 64)
	o := OverwriteReceipt{ConfirmationID: op, PairID: pair, Direction: KeepApp, Revision: Revision(tree, false), Fingerprint: hash, ChromeHash: hash, Tree: tree, AcceptedAt: at - 1}
	check(o, op, true)
	o.FinalizeID = &final
	check(o, final, true)
	check(o, op, false)
	o.PairID = profile
	check(o, final, false)
}
