package handler

import (
	"fmt"

	"github.com/FleyX/bookmark/internal/sync/service"
)

type node struct {
	AppID    *int64  `json:"appId"`
	ChromeID *string `json:"chromeId"`
	Title    string  `json:"title"`
	URL      *string `json:"url"`
	Children []*node `json:"children"`
}

type affectedProfile struct {
	ProfileUUID string `json:"profileUuid"`
	PairID      string `json:"pairId"`
	Root        int64  `json:"appRootBookmarkId"`
}

type preview struct {
	PairID       string            `json:"pairId"`
	Direction    string            `json:"direction"`
	Fingerprint  string            `json:"fingerprint"`
	AppRevision  string            `json:"appRevision"`
	DeletedCount int               `json:"deletedCount"`
	Affected     []affectedProfile `json:"affectedProfiles"`
	Tree         []*node           `json:"tree"`
}

type confirmation struct {
	Stale       bool     `json:"stale"`
	Replayed    bool     `json:"replayed"`
	Preview     *preview `json:"preview"`
	PairID      *string  `json:"pairId"`
	OperationID *string  `json:"operationId"`
	Revision    *string  `json:"revision"`
	Tree        []*node  `json:"tree"`
}

// Keep the lexicographic field order of the original map responses.
type state struct {
	Accepted    *acceptedOperation `json:"acceptedOperation"`
	AppRevision string             `json:"appRevision"`
	PairID      string             `json:"pairId"`
	Revision    string             `json:"revision"`
	Tree        []*node            `json:"tree"`
}

type operation struct {
	OperationID string  `json:"operationId"`
	Replayed    bool    `json:"replayed"`
	Revision    string  `json:"revision"`
	Tree        []*node `json:"tree"`
}

type mergeResult struct {
	PairID string  `json:"pairId"`
	Tree   []*node `json:"tree"`
}

type acceptedOperation struct {
	OperationID string  `json:"operationId"`
	Revision    string  `json:"revision"`
	Tree        []*node `json:"tree"`
	AcceptedAt  int64   `json:"acceptedAt,string"`
}

func output(n *service.Node) *node {
	return &node{AppID: n.AppID, ChromeID: n.ChromeID, Title: n.Title, URL: n.URL, Children: convert(n.Children, output)}
}

func previewResponse(p *service.Preview) *preview {
	if p == nil {
		return nil
	}
	affected := make([]affectedProfile, len(p.Affected))
	for i, profile := range p.Affected {
		affected[i] = affectedProfile(profile)
	}
	return &preview{PairID: p.PairID, Direction: p.Direction, Fingerprint: p.Fingerprint, AppRevision: p.AppRevision, DeletedCount: p.DeletedCount, Affected: affected, Tree: convert(p.Tree, output)}
}

func response(result any) (any, error) {
	switch r := result.(type) {
	case nil:
		return nil, nil
	case service.State:
		var accepted *acceptedOperation
		if a := r.Accepted; a != nil {
			accepted = &acceptedOperation{a.OperationID, a.Revision, convert(a.Tree, output), a.AcceptedAt}
		}
		return state{Accepted: accepted, AppRevision: r.AppRevision, PairID: r.PairID, Revision: r.Revision, Tree: convert(r.Tree, output)}, nil
	case service.Operation:
		return operation{OperationID: r.OperationID, Replayed: r.Replayed, Revision: r.Revision, Tree: convert(r.Tree, output)}, nil
	case service.MergeResult:
		return mergeResult{PairID: r.PairID, Tree: convert(r.Tree, output)}, nil
	case *service.Preview:
		return previewResponse(r), nil
	case *service.Confirmation:
		return &confirmation{Stale: r.Stale, Replayed: r.Replayed, Preview: previewResponse(r.Preview), PairID: r.PairID, OperationID: r.OperationID, Revision: r.Revision, Tree: convert(r.Tree, output)}, nil
	default:
		return nil, fmt.Errorf("unknown sync result %T", result)
	}
}
