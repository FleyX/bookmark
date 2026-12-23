package handler

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/FleyX/bookmark/internal/apperr"
	"github.com/FleyX/bookmark/internal/sync/service"
)

type request struct {
	PairID, ProfileUUID, ChromeRootID                      string
	AppRootBookmarkID                                      *int64
	ChromeTree                                             []*chromeNode
	CopyAssociations                                       []*copyAssociation
	ReplacementPairID, ChromeRootTitle, ChromeRootParentID *string
	Direction, Fingerprint, OperationID, Revision          string
	ReceiptOnly                                            bool
	ConfirmationID, FinalizeOperationID                    string
	Tree                                                   []*submittedNode
}

type chromeNode struct {
	ID         string
	Title, URL *string
	Children   []*chromeNode
}

type submittedNode struct {
	AppID                *int64
	ChromeID, Title, URL *string
	Children             []*submittedNode
}

type copyAssociation struct {
	AppBookmarkID            *int64
	ChromeID, ChromeParentID string
}

// Preserve nil items for the legacy two-stage validation and distinguish
// missing trees from explicitly submitted empty trees.
func convert[A, B any](items []*A, f func(*A) *B) []*B {
	if items == nil {
		return nil
	}
	out := make([]*B, len(items))
	for i, item := range items {
		if item != nil {
			out[i] = f(item)
		}
	}
	return out
}

func chrome(n *chromeNode) *service.ChromeNode {
	return &service.ChromeNode{ID: n.ID, Title: n.Title, URL: n.URL, Children: convert(n.Children, chrome)}
}

func submitted(n *submittedNode) *service.SubmittedNode {
	return &service.SubmittedNode{AppID: n.AppID, ChromeID: n.ChromeID, Title: n.Title, URL: n.URL, Children: convert(n.Children, submitted)}
}

func (r request) input() *service.Input {
	return &service.Input{
		PairID: r.PairID, ProfileUUID: r.ProfileUUID, ChromeRootID: r.ChromeRootID, AppRootBookmarkID: r.AppRootBookmarkID,
		ChromeTree: convert(r.ChromeTree, chrome), Tree: convert(r.Tree, submitted),
		CopyAssociations:  convert(r.CopyAssociations, func(c *copyAssociation) *service.CopyAssociation { return (*service.CopyAssociation)(c) }),
		ReplacementPairID: r.ReplacementPairID, ChromeRootTitle: r.ChromeRootTitle, ChromeRootParentID: r.ChromeRootParentID,
		Direction: r.Direction, Fingerprint: r.Fingerprint, OperationID: r.OperationID, Revision: r.Revision,
		ReceiptOnly: r.ReceiptOnly, ConfirmationID: r.ConfirmationID, FinalizeOperationID: r.FinalizeOperationID,
	}
}

type Handler struct{ Service *service.Service }

func (h Handler) Handle(w http.ResponseWriter, r *http.Request, action string, owner int64) (any, error) {
	body := new(request)
	if action == "state" {
		q := r.URL.Query()
		body.PairID, body.ProfileUUID, body.OperationID = q.Get("pairId"), q.Get("profileUuid"), q.Get("operationId")
	} else {
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 10<<20))
		if decoder.Decode(&body) != nil || body == nil || decoder.Decode(new(any)) != io.EOF {
			return nil, io.ErrUnexpectedEOF
		}
	}
	in := body.input()
	if action != "state" {
		if message := in.FormError(action); message != "" {
			return nil, apperr.Invalid(message)
		}
	}
	result, err := h.Service.Sync(r.Context(), owner, action, in)
	if err != nil {
		return nil, err
	}
	return response(result)
}
