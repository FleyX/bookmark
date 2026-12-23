// Package domain reconciles a single pair against a locked bookmark projection.
package domain

import (
	"encoding/json"

	"github.com/FleyX/bookmark/internal/apperr"
)

type Error = apperr.Rule

// SyncNode distinguishes an unassigned ID, a leaf (children:null) and an
// empty folder (url:null, children:[]). These distinctions also enter hashes.
type SyncNode struct {
	AppID    *int64      `json:"appId"`
	ChromeID *string     `json:"chromeId"`
	Title    string      `json:"title"`
	URL      *string     `json:"url"`
	Children []*SyncNode `json:"children"`
}

type Profile struct {
	ProfileUUID string `json:"profileUuid"`
	PairID      string `json:"pairId"`
	Root        int64  `json:"appRootBookmarkId"`
}

type Pair struct {
	Profile
	Owner                    int64
	ChromeRoot, Path, LastID string
	Receipt                  json.RawMessage
}

type Plan struct {
	Owner               int64
	In                  *SyncInput
	RootPath, RootTitle string
	Tree                []*SyncNode
	Current             map[int64]*SyncNode
	Mappings            map[int64]string
	Parents             map[string]string
	Affected            []Profile
}

// This is the V33 lastOperationResult shape. State returns the snapshot even
// when a later web edit has made the live tree different from this receipt.
type AcceptedOperation struct {
	OperationID string      `json:"operationId"`
	Revision    string      `json:"revision"`
	Tree        []*SyncNode `json:"tree"`
	AcceptedAt  int64       `json:"acceptedAt,string"`
}

type Preview struct {
	PairID       string
	Direction    string
	Fingerprint  string
	AppRevision  string
	DeletedCount int
	Affected     []Profile
	Tree         []*SyncNode
}

type OverwriteReceipt struct {
	ConfirmationID string      `json:"confirmationId"`
	FinalizeID     *string     `json:"finalizeOperationId"`
	PairID         string      `json:"pairId"`
	Direction      string      `json:"direction"`
	Fingerprint    string      `json:"fingerprint"`
	ChromeHash     string      `json:"chromeTreeHash"`
	Revision       string      `json:"revision"`
	DeletedCount   int         `json:"deletedCount"`
	Affected       []Profile   `json:"affectedProfiles"`
	Tree           []*SyncNode `json:"tree"`
	AcceptedAt     int64       `json:"acceptedAt,string"`
}

type Confirmation struct {
	Stale       bool
	Replayed    bool
	Preview     *Preview
	PairID      *string
	OperationID *string
	Revision    *string
	Tree        []*SyncNode
}

func (r *OverwriteReceipt) Accepted(replay bool) *Confirmation {
	return &Confirmation{Replayed: replay, PairID: &r.PairID, OperationID: &r.ConfirmationID, Revision: &r.Revision, Tree: r.Tree}
}
