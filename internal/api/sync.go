package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/FleyX/bookmark/internal/apperr"
	"github.com/FleyX/bookmark/internal/bookmarks"
)

func (a API) syncRequest(w http.ResponseWriter, r *http.Request, owner int64) Result {
	action := strings.TrimPrefix(r.URL.Path, prefix+"/bookmark/sync/")
	in := new(bookmarks.SyncInput)
	if action == "state" {
		q := r.URL.Query()
		in.PairID = q.Get("pairId")
		in.ProfileUUID = q.Get("profileUuid")
		in.OperationID = q.Get("operationId")
	} else {
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 10<<20))
		if decoder.Decode(&in) != nil || in == nil || decoder.Decode(new(any)) != io.EOF {
			return Failure(0, "服务器异常")
		}
		if message := in.FormError(action); message != "" {
			return a.outcome(nil, apperr.Invalid(message))
		}
	}
	return a.outcome(a.Bookmarks.Sync(r.Context(), owner, action, in))
}
