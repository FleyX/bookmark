package repository

import "context"

func (r *Accounts) EmailExists(ctx context.Context, email string) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx, "SELECT EXISTS(SELECT FROM users WHERE lower(email)=lower($1))", email).Scan(&exists)
	return exists, err
}

func (r *Accounts) SaveEmailChange(ctx context.Context, id int64, secret []byte, email string) error {
	_, err := r.db.Exec(ctx, `INSERT INTO email_changes(user_id,secret_hash,email,new_email,expires_at)
 SELECT user_id,$2,email,$3,clock_timestamp()+interval '1 day' FROM users WHERE user_id=$1
 ON CONFLICT(user_id) DO UPDATE SET email=excluded.email,new_email=excluded.new_email,
 secret_hash=excluded.secret_hash,expires_at=excluded.expires_at`, id, secret, email)
	if err != nil {
		return err
	}
	_, err = r.db.Exec(ctx, "UPDATE users SET new_email=$1 WHERE user_id=$2", email, id)
	return err
}

func (r *Accounts) LockEmailChange(ctx context.Context, secret []byte) error {
	var id int64
	// Serialize with issuance before reading the current link. A previous
	// link must fail even if its replacement has the same target address.
	err := r.db.QueryRow(ctx, `SELECT u.user_id FROM users u JOIN email_changes c USING(user_id)
        WHERE c.secret_hash=$1 FOR UPDATE OF u`, secret).Scan(&id)
	return err
}

func (r *Accounts) ApplyEmailChange(ctx context.Context, secret []byte) (int64, error) {
	var id int64
	err := r.db.QueryRow(ctx, `UPDATE users u SET email=u.new_email,new_email='' FROM email_changes c
 WHERE c.secret_hash=$1 AND c.expires_at>clock_timestamp() AND u.user_id=c.user_id
 AND u.email=c.email AND u.new_email=c.new_email RETURNING u.user_id`, secret).Scan(&id)
	return id, err
}

func (r *Accounts) RemoveEmailChange(ctx context.Context, id int64) error {
	_, err := r.db.Exec(ctx, "DELETE FROM email_changes WHERE user_id=$1", id)
	return err
}
