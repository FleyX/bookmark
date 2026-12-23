// Package service coordinates tree changes, owner locks and version updates.
package service

import (
	"context"
	"time"

	"github.com/FleyX/bookmark/internal/apperr"
	"github.com/FleyX/bookmark/internal/bookmarks/domain"
	"github.com/FleyX/bookmark/internal/bookmarks/repository"
)

type Node = domain.Node
type Edit = domain.Edit
type Input = domain.Input
type Move = domain.Move
type Deletion = domain.Deletion
type Error = apperr.Rule

const (
	invalidRequest = domain.InvalidRequest
	StaleNode      = domain.StaleNode
	StaleFolder    = domain.StaleFolder
)

type Icons struct {
	Inline  func(string) string
	Display func(int, string) string
}

type Within func(context.Context, func(Transaction) error) error
type ReadSnapshot func(context.Context, func(repository.Store) error) error

type Service struct {
	store    repository.Store
	within   Within
	snapshot ReadSnapshot
	icons    Icons
}

func New(store repository.Store, within Within, snapshot ReadSnapshot, icons Icons) *Service {
	return &Service{store: store, within: within, snapshot: snapshot, icons: icons}
}

// Transaction binds the tree and the sync mapping cleanup to the same transaction.
type Transaction struct {
	store repository.Store
	prune PruneMappings
}

type PruneMappings func(ctx context.Context, owner, id int64, path string) error

func Bind(store repository.Store, prune PruneMappings) Transaction {
	return Transaction{store: store, prune: prune}
}

// Writer is scoped to the owner lock and must not escape WithOwner.
type Writer struct {
	tx      Transaction
	owner   int64
	changed bool
}

// WithOwner participates in an existing transaction. A replay or read-only
// sync request keeps the old version. All other changes share one increment.
func (tx Transaction) WithOwner(ctx context.Context, owner int64, work func(*Writer) error) error {
	if err := tx.store.LockOwner(ctx, owner); err != nil {
		return err
	}
	w := &Writer{tx: tx, owner: owner}
	if err := work(w); err != nil {
		return err
	}
	if w.changed {
		return tx.store.BumpVersion(ctx, owner)
	}
	return nil
}

func (s Service) mutate(ctx context.Context, owner int64, change func(Transaction) error) error {
	return s.within(ctx, func(tx Transaction) error {
		return tx.WithOwner(ctx, owner, func(w *Writer) error {
			w.changed = true
			return change(tx)
		})
	})
}

func requireFolder(ctx context.Context, store nodeFinder, owner int64, path *string) (int64, error) {
	id, err := domain.FolderID(path)
	if err != nil {
		return 0, err
	}
	n, err := store.Find(ctx, owner, id)
	if err != nil {
		return 0, err
	}
	return id, domain.CheckFolder(n, *path)
}

func (s Service) Add(ctx context.Context, owner int64, in Input) (Node, error) {
	var n Node
	var icon string
	if in.Type != nil && *in.Type == 0 {
		icon = s.icons.Inline(in.Icon)
	}
	err := s.mutate(ctx, owner, func(tx Transaction) error {
		store := tx.store
		if in.Path == nil || *in.Path != "" {
			if _, err := requireFolder(ctx, store, owner, in.Path); err != nil {
				return err
			}
		}
		if in.Name == nil || in.Type == nil || in.URL == nil || !domain.FitsBookmark(*in.Name, *in.URL) {
			return invalidRequest
		}
		sort, err := store.NextSort(ctx, owner, *in.Path)
		if err != nil {
			return err
		}
		now := time.Now().UnixMilli()
		n = Node{
			Type: *in.Type, UserID: &owner, Path: *in.Path, Name: *in.Name, URL: *in.URL,
			IconURL: in.IconURL, Icon: icon, Sort: sort, SearchKey: SearchKey(*in.Name, *in.URL),
			AddTime: &now, CreateTime: &now,
		}
		return store.Insert(ctx, owner, &n)
	})
	n.Icon = s.icons.Display(n.Type, n.Icon)
	return n, err
}

func (s Service) Update(ctx context.Context, owner int64, in Input) (Edit, error) {
	var e Edit
	err := s.mutate(ctx, owner, func(tx Transaction) error {
		store := tx.store
		n, err := store.Find(ctx, owner, in.BookmarkID)
		if err != nil {
			return err
		}
		e, err = in.Apply(n)
		if err != nil {
			return err
		}
		// Java clears the folder key on edit. Clients index folder names directly.
		if n.Type == 0 {
			e.SearchKey = SearchKey(e.Name, e.URL)
		}
		if err = store.Edit(ctx, owner, e); err != nil {
			return err
		}
		e.Icon = s.icons.Display(n.Type, e.Icon)
		return nil
	})
	return e, err
}

func (s Service) Move(ctx context.Context, owner int64, m Move) error {
	return s.mutate(ctx, owner, func(tx Transaction) error {
		return moveNode(ctx, tx.store, tx.prune, owner, m)
	})
}

type nodeFinder interface {
	Find(context.Context, int64, int64) (*Node, error)
}

type positions interface {
	nodeFinder
	NextSort(context.Context, int64, string) (int64, error)
	MakeGap(context.Context, int64, string, int64) error
	Repath(context.Context, int64, string, string) error
	Position(context.Context, int64, int64, string, int64) error
}

func moveNode(ctx context.Context, store positions, prune PruneMappings, owner int64, m Move) error {
	n, err := store.Find(ctx, owner, m.BookmarkID)
	if err != nil {
		return err
	}
	if err = m.CheckSource(n); err != nil {
		return err
	}
	if m.TargetPath == nil || *m.TargetPath != "" {
		if _, err = requireFolder(ctx, store, owner, m.TargetPath); err != nil {
			return err
		}
	}
	plan, err := m.Plan(*n)
	if err != nil {
		return err
	}
	target := *m.TargetPath
	if plan.Append {
		plan.Sort, err = store.NextSort(ctx, owner, target)
	} else {
		err = store.MakeGap(ctx, owner, target, plan.Sort)
	}
	if err != nil {
		return err
	}
	if plan.MoveSubtree {
		if err = store.Repath(ctx, owner, plan.Source, plan.Destination); err != nil {
			return err
		}
	}
	if err = store.Position(ctx, owner, m.BookmarkID, target, plan.Sort); err != nil {
		return err
	}

	if plan.PathChanged {
		return prune(ctx, owner, m.BookmarkID, plan.Destination)
	}
	return nil
}

func (s Service) Delete(ctx context.Context, owner int64, d Deletion) error {
	if d.PathList == nil || d.BookmarkIDList == nil {
		return invalidRequest
	}
	return s.mutate(ctx, owner, func(tx Transaction) error {
		store := tx.store
		if len(d.BookmarkIDList) > 0 {
			valid, err := store.AllLinks(ctx, owner, d.BookmarkIDList)
			if err != nil {
				return err
			}
			if !valid {
				return domain.StaleNode
			}
		}
		ids := d.BookmarkIDList
		for _, path := range d.PathList {
			id, err := requireFolder(ctx, store, owner, &path)
			if err != nil {
				return err
			}
			ids = append(ids, id)
		}
		return store.Delete(ctx, owner, ids, d.PathList)
	})
}
