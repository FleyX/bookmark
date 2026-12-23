// Package service coordinates sync operations under the bookmark owner lock.
package service

import (
	"context"
	"strconv"
	"strings"

	"github.com/FleyX/bookmark/internal/apperr"
	bookmarks "github.com/FleyX/bookmark/internal/bookmarks/service"
	"github.com/FleyX/bookmark/internal/sync/domain"
)

type Store interface {
	Pair(context.Context, int64, string, string, bool) (*domain.Pair, error)
	Peers(context.Context, int64, string) ([]domain.Pair, error)
	Conflict(context.Context, int64, []string, []string) (bool, error)
	RemovePair(context.Context, int64, string) error
	InsertPair(context.Context, int64, domain.Profile, string) error
	Mappings(context.Context, int64, string) (map[int64]string, error)
	SaveMappings(context.Context, int64, string, []int64, []int64, []string) error
	SaveOperation(context.Context, int64, string, string, int64, any) (bool, error)
	PruneMovedMappings(context.Context, int64, int64, string) error
}

type Transaction struct {
	Tree  bookmarks.Transaction
	store Store
}

// Bind gives web moves the same scope cleanup used by sync replacements.
// Both services participate in the caller's transaction and owner lock.
func Bind(store Store, tree func(bookmarks.PruneMappings) bookmarks.Transaction) Transaction {
	return Transaction{Tree: tree(store.PruneMovedMappings), store: store}
}

type treeWriter interface {
	Find(context.Context, int64) (*bookmarks.Node, error)
	WalkSubtree(context.Context, string, func(bookmarks.Node) error) error
	SaveNode(context.Context, *bookmarks.Node) error
	DeleteNodes(context.Context, []int64) error
}

type Within func(context.Context, func(Transaction) error) error
type Service struct{ within Within }

func New(within Within) *Service { return &Service{within: within} }

type session struct {
	domain.Plan
	ctx    context.Context
	store  Store
	pair   *domain.Pair
	sorts  map[int64]int64
	paths  map[int64]string
	writer treeWriter
	moved  bool
}

func (s Service) Sync(ctx context.Context, owner int64, action string, in *Input) (any, error) {
	request := *in
	in = &request
	ss := &session{ctx: ctx, Plan: domain.Plan{Owner: owner, In: in, Affected: []domain.Profile{}}}
	switch action {
	case "state":
		if strings.TrimSpace(in.OperationID) != "" && !domain.UUID.MatchString(in.OperationID) {
			return nil, apperr.Rule("同步操作 id 格式不正确")
		}
		if !domain.UUID.MatchString(in.PairID) || !domain.UUID.MatchString(in.ProfileUUID) {
			return nil, apperr.Rule("同步目录对参数格式不正确")
		}
	case "merge", "overwrite/preview", "overwrite/confirm":
		ss.Parents = map[string]string{in.ChromeRootID: ""}
		if err := domain.ValidateChrome(in.ChromeTree, in.ChromeRootID, ss.Parents, 0); err != nil {
			return nil, err
		}
		if action == "merge" {
			in.ChromeRootParentID = nil
			in.ReplacementPairID = nil
		}
	}
	var result any
	err := s.within(ctx, func(tx Transaction) error {
		return tx.Tree.WithOwner(ctx, owner, func(w *bookmarks.Writer) error {
			ss.store, ss.writer = tx.store, w
			var err error
			result, err = ss.run(action)
			return err
		})
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *session) run(action string) (any, error) {
	in := s.In

	overwrite := action == "overwrite/confirm" || action == "overwrite/finalize"
	pair, err := s.store.Pair(s.ctx, s.Owner, in.PairID, in.OperationID, overwrite)
	if err != nil {
		return nil, err
	}
	s.pair = pair
	if action == "state" || action == "apply" || action == "overwrite/finalize" {
		if s.pair == nil {
			return nil, apperr.Rule("同步目录对不存在")
		}
		if pair.Owner != s.Owner || pair.ProfileUUID != in.ProfileUUID {
			return nil, apperr.Rule("同步目录对与当前账号或 Chrome 配置文件不匹配")
		}
		in.AppRootBookmarkID = &pair.Root
		in.ChromeRootID = pair.ChromeRoot
	} else if s.pair != nil && (pair.Owner != s.Owner || pair.ProfileUUID != in.ProfileUUID || pair.ChromeRoot != in.ChromeRootID || pair.Root != *in.AppRootBookmarkID) {
		return nil, apperr.Rule("配对标识已绑定到其他目录或账号")
	}
	switch action {
	case "apply":
		r, err := s.accepted()
		if err != nil {
			return nil, err
		}
		if r != nil {
			return operation(r, true), nil
		}
		in.ReplacementPairID, in.ChromeRootParentID = nil, nil
	case "unpair":
		return nil, s.store.RemovePair(s.ctx, s.Owner, in.PairID)
	case "overwrite/confirm":
		if result, err := s.lookupConfirmation(); err != nil || result != nil {
			return result, err
		}
	case "overwrite/finalize":
		return s.finalize()
	}
	if err := s.loadRoot(); err != nil {
		return nil, err
	}
	if action != "state" && action != "apply" {
		if err := s.checkScope(action); err != nil {
			return nil, err
		}
	}
	if err := s.loadTree(); err != nil {
		return nil, err
	}
	switch action {
	case "state":
		return s.state()
	case "apply":
		return s.apply()
	case "merge":
		return s.merge()
	case "overwrite/preview":
		return s.Preview(), nil
	case "overwrite/confirm":
		return s.confirm()
	}
	return nil, apperr.Rule("服务器异常")
}

func (s *session) loadRoot() error {
	n, err := s.writer.Find(s.ctx, *s.In.AppRootBookmarkID)
	if err != nil {
		return err
	}
	if n == nil {
		return apperr.Rule("应用同步目录不存在或无权访问")
	}
	if n.Type != 1 {
		return apperr.Rule("所选应用书签不是目录")
	}
	s.RootPath, s.RootTitle = n.FullPath(), n.Name
	return nil
}

func (s *session) checkScope(action string) error {
	in := s.In
	if in.ReplacementPairID != nil && *in.ReplacementPairID == in.PairID {
		return apperr.Rule("新配对不能复用待替换配对 id")
	}

	pairs, err := s.store.Peers(s.ctx, s.Owner, in.PairID)
	if err != nil {
		return err
	}
	peers, err := s.CheckScope(action, pairs)
	if err != nil {
		return err
	}
	if len(peers) > 0 {
		ids := make([]string, 0, len(s.Parents))
		for id := range s.Parents {
			ids = append(ids, id)
		}

		conflict, err := s.store.Conflict(s.ctx, s.Owner, peers, ids)
		if err != nil {
			return err
		}
		if conflict {
			return domain.Overlap
		}
	}
	if action == "apply" {
		return s.CheckLegacyMappings()
	}
	return nil
}

func (s *session) register() error {
	in := s.In
	if s.pair != nil {
		return nil
	}
	if in.ReplacementPairID != nil {
		if err := s.store.RemovePair(s.ctx, s.Owner, *in.ReplacementPairID); err != nil {
			return err
		}
	}

	return s.store.InsertPair(s.ctx, s.Owner, domain.Profile{ProfileUUID: in.ProfileUUID, PairID: in.PairID, Root: *in.AppRootBookmarkID}, in.ChromeRootID)
}

func childPath(path string, id int64) string { return path + "." + strconv.FormatInt(id, 10) }

// Read the entire pair once, including V33 mappings outside the current
// subtree. Keep it separate from the mutable projection used during merge.
func (s *session) loadTree() error {
	mappings, err := s.store.Mappings(s.ctx, s.Owner, s.In.PairID)
	if err != nil {
		return err
	}
	s.Mappings = mappings
	s.Current = map[int64]*domain.SyncNode{}
	s.sorts = map[int64]int64{}
	s.paths = map[int64]string{}
	s.Tree = []*domain.SyncNode{}
	children := map[string]*[]*domain.SyncNode{s.RootPath: &s.Tree}
	return s.writer.WalkSubtree(s.ctx, s.RootPath, func(row bookmarks.Node) error {
		id, path := row.ID, row.Path
		n := &domain.SyncNode{AppID: &id, Title: row.Name}
		if row.Type == 0 {
			n.URL = &row.URL
		}
		if chrome, ok := s.Mappings[id]; ok {
			n.ChromeID = &chrome
		}
		s.Current[id] = n
		s.sorts[id] = row.Sort
		s.paths[id] = path
		siblings := children[path]
		if siblings == nil {
			return bookmarks.StaleFolder
		}
		*siblings = append(*siblings, n)
		if n.URL == nil {
			n.Children = []*domain.SyncNode{}
			children[childPath(path, id)] = &n.Children
		}
		return nil
	})
}

func (s *session) state() (any, error) {
	accepted, err := s.accepted()
	if err != nil {
		return nil, err
	}

	return State{PairID: s.In.PairID, Revision: domain.Revision(s.Tree, true), AppRevision: domain.Revision(s.Tree, false), Tree: s.Tree, Accepted: accepted}, nil
}
