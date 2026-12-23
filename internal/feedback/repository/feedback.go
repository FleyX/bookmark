package repository

import (
	"context"

	"github.com/FleyX/bookmark/internal/feedback/domain"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Feedback struct{ db *pgxpool.Pool }

func New(db *pgxpool.Pool) *Feedback { return &Feedback{db} }

func (r *Feedback) Insert(ctx context.Context, entry domain.Feedback) error {
	_, err := r.db.Exec(ctx, "INSERT INTO feedback(user_id,type,content) VALUES($1,$2,$3)", entry.UserID, entry.Kind, entry.Content)
	return err
}
