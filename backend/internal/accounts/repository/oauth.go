package repository

import "context"

func (r *Accounts) LockGitHub(ctx context.Context, githubID int64) (int64, bool, error) {
	var id int64
	var enabled bool
	err := r.db.QueryRow(ctx, "SELECT user_id,status=1 FROM users WHERE github_id=$1 FOR UPDATE", githubID).Scan(&id, &enabled)
	return id, enabled, err
}

func (r *Accounts) LockBinding(ctx context.Context, email string) (int64, int64, bool, error) {
	var id, linked int64
	var enabled bool
	err := r.db.QueryRow(ctx, `SELECT user_id,github_id,status=1 FROM users WHERE lower(email)=lower($1) FOR UPDATE`, email).Scan(&id, &linked, &enabled)
	return id, linked, enabled, err
}

func (r *Accounts) LinkGitHub(ctx context.Context, id, githubID int64) error {
	_, err := r.db.Exec(ctx, "UPDATE users SET github_id=$1 WHERE user_id=$2", githubID, id)
	return err
}

func (r *Accounts) NameTaken(ctx context.Context, name string) (bool, error) {
	var taken bool
	err := r.db.QueryRow(ctx, "SELECT EXISTS(SELECT FROM users WHERE lower(username)=lower($1))", name).Scan(&taken)
	return taken, err
}
