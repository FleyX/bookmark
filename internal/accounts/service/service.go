package service

import (
	"context"
	"errors"
	"strings"

	"github.com/FleyX/bookmark/internal/accounts/domain"
	"github.com/FleyX/bookmark/internal/accounts/repository"
	"github.com/FleyX/bookmark/internal/apperr"
)

type User = domain.User
type Profile = domain.Profile
type Announcement = domain.Announcement
type UserPage = domain.UserPage
type Identity = domain.Identity

// Tx binds account writes and preference initialization to the same transaction.
type Tx struct {
	*repository.Accounts
	InitializePreferences func(context.Context, int64) error
}

type Transaction func(context.Context, func(Tx) error) error

type Transactions struct {
	Write, ReadSnapshot, ReadCommitted Transaction
}

type Config struct {
	Secret []byte
	Host   string
	Mail   func(context.Context, string, string, string) error
	GitHub func(context.Context, string) (Identity, error)
}

type Service struct {
	store  *repository.Accounts
	tx     Transactions
	config Config
}

func New(store *repository.Accounts, tx Transactions, config Config) *Service {
	return &Service{store: store, tx: tx, config: config}
}

func form(msg string) error    { return apperr.Invalid(msg) }
func failure(msg string) error { return apperr.Rule(msg) }

func sessionError(err error) error {
	if errors.Is(err, repository.ErrMissing) {
		return apperr.Unauthenticated
	}
	return err
}

func (s *Service) Initialize(ctx context.Context, password string) error {
	if strings.TrimSpace(string(s.config.Secret)) == "" {
		return errors.New("缺少 JWT_SECRET")
	}
	return s.tx.Write(ctx, func(tx Tx) error {
		initialized, err := tx.LockSite(ctx)
		if err != nil || initialized {
			return err
		}
		occupied, err := tx.Occupied(ctx)
		if err != nil {
			return err
		}
		if !occupied {
			if err := domain.ValidateInitialPassword(password); err != nil {
				return err
			}
			if _, err := tx.create(ctx, domain.NewAccount{Name: "admin", Email: "admin@example.com", Hash: passwordHash(password), Admin: true, GitHubID: -1}); err != nil {
				return err
			}
		}
		return tx.MarkInitialized(ctx)
	})
}

func (tx Tx) create(ctx context.Context, u domain.NewAccount) (int64, error) {
	id, err := tx.Insert(ctx, u)
	if err != nil {
		return 0, err
	}
	return id, tx.InitializePreferences(ctx, id)
}

func (s *Service) Register(ctx context.Context, name, email, password string) (string, error) {
	if err := domain.ValidateRegistration(name, email, password); err != nil {
		return "", err
	}
	var token string
	err := s.tx.Write(ctx, func(tx Tx) error {
		id, err := tx.create(ctx, domain.NewAccount{Name: name, Email: email, Hash: passwordHash(password), GitHubID: -1})
		switch repository.Duplicate(err) {
		case repository.DuplicateName:
			return form("用户名已经被注册")
		case repository.DuplicateEmail:
			return form("邮箱已经被注册")
		}
		if err != nil {
			return err
		}
		token, err = s.issue(ctx, tx, id, expiry(true))
		return err
	})
	return token, err
}

func (s *Service) Profile(ctx context.Context, id int64) (Profile, error) {
	p, err := s.store.Profile(ctx, id)
	return p, sessionError(err)
}
