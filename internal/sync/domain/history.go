package domain

import (
	"encoding/json"
	"strings"
)

// History preserves the distinction between a missing and an incomplete V33 receipt.
type History struct {
	PairID, ProfileUUID, ChromeRoot string
	OperationID                     *string
	AcceptedAt                      *int64
	Result                          *string
}

// Valid checks the V33 snapshot in isolation. A later web edit
// may have moved or deleted any of its nodes. visit reserves historical IDs
// and checks ownership where the record still exists.
func (h History) Valid(visit func(int64) bool) bool {
	pair, profile, root := h.PairID, h.ProfileUUID, h.ChromeRoot
	operation, accepted, result := h.OperationID, h.AcceptedAt, h.Result
	if !UUID.MatchString(pair) || !UUID.MatchString(profile) || strings.TrimSpace(root) == "" {
		return false
	}
	if operation == nil {
		return accepted == nil && result == nil
	}
	if !UUID.MatchString(*operation) || accepted == nil || *accepted <= 0 || result == nil {
		return false
	}
	var r AcceptedOperation
	if json.Unmarshal([]byte(*result), &r) != nil || r.AcceptedAt <= 0 || r.Tree == nil {
		return false
	}
	withChrome := true
	if r.OperationID != "" {
		if r.OperationID != *operation || r.AcceptedAt != *accepted {
			return false
		}
	} else {
		// Java writes the two overwrite timestamps in separate clock reads.
		var o OverwriteReceipt
		if json.Unmarshal([]byte(*result), &o) != nil || o.PairID != pair || !UUID.MatchString(o.ConfirmationID) ||
			!FingerprintFormat.MatchString(o.Fingerprint) || !FingerprintFormat.MatchString(o.ChromeHash) ||
			(o.Direction != KeepApp && o.Direction != KeepBrowser) {
			return false
		}
		id := o.ConfirmationID
		if o.FinalizeID != nil {
			if o.Direction != KeepApp {
				return false
			}
			id = *o.FinalizeID
		}
		if id != *operation {
			return false
		}
		for _, p := range o.Affected {
			if !visit(p.Root) {
				return false
			}
		}
		withChrome = o.Direction == KeepBrowser
	}
	apps := map[int64]bool{}
	chrome := map[string]bool{root: true}
	var valid func([]*SyncNode) bool
	valid = func(tree []*SyncNode) bool {
		for _, n := range tree {
			if n == nil || n.AppID == nil || *n.AppID <= 0 || apps[*n.AppID] || !visit(*n.AppID) ||
				(n.URL == nil) != (n.Children != nil) {
				return false
			}
			apps[*n.AppID] = true
			if n.ChromeID != nil {
				if strings.TrimSpace(*n.ChromeID) == "" || chrome[*n.ChromeID] {
					return false
				}
				chrome[*n.ChromeID] = true
			}
			if !valid(n.Children) {
				return false
			}
		}
		return true
	}
	return valid(r.Tree) && Revision(r.Tree, withChrome) == r.Revision
}
