package main

import (
	"context"

	feedbackhandler "github.com/FleyX/bookmark/internal/feedback/handler"
	feedbackrepo "github.com/FleyX/bookmark/internal/feedback/repository"
	feedback "github.com/FleyX/bookmark/internal/feedback/service"
	"github.com/FleyX/bookmark/internal/postgres"
	preferencehandler "github.com/FleyX/bookmark/internal/preferences/handler"
	preferencerepo "github.com/FleyX/bookmark/internal/preferences/repository"
	preferences "github.com/FleyX/bookmark/internal/preferences/service"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func initializePreferences(ctx context.Context, tx pgx.Tx, id int64) error {
	return preferences.Initialize(ctx, preferencerepo.New(tx), id)
}

func newPreferences(db *pgxpool.Pool) preferencehandler.Handler {
	transaction := postgres.NewTransaction(db, func(tx pgx.Tx) preferences.Selection { return preferencerepo.New(tx) })
	return preferencehandler.Handler{Service: preferences.New(preferencerepo.New(db), transaction)}
}

func newFeedback(db *pgxpool.Pool) feedbackhandler.Handler {
	return feedbackhandler.Handler{Service: feedback.New(feedbackrepo.New(db))}
}
