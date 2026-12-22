package bookmarks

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
	if !ValidSyncHistory(pair, profile, "root", nil, nil, nil, visit) || ValidSyncHistory(pair, profile, "root", &op, nil, nil, visit) {
		t.Fatal("incomplete receipt")
	}
	check := func(r any, which string, want bool) {
		t.Helper()
		raw, _ := json.Marshal(r)
		s := string(raw)
		if ValidSyncHistory(pair, profile, "root", &which, &at, &s, visit) != want {
			t.Fatal("unexpected receipt validation")
		}
	}
	a := acceptedOperation{op, revision(tree, true), tree, at}
	check(a, op, true)
	check(a, final, false)
	a.Tree = []*SyncNode{nil}
	check(a, op, false)
	a.Tree = []*SyncNode{{AppID: &id, Title: "改变", Children: []*SyncNode{}}}
	check(a, op, false)
	hash := strings.Repeat("a", 64)
	o := overwriteReceipt{ConfirmationID: op, PairID: pair, Direction: keepApp, Revision: revision(tree, false), Fingerprint: hash, ChromeHash: hash, Tree: tree, AcceptedAt: at - 1}
	check(o, op, true)
	o.FinalizeID = &final
	check(o, final, true)
	check(o, op, false)
	o.PairID = profile
	check(o, final, false)
}
