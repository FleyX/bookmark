package repository

import "context"

func (r *Accounts) LockPassword(ctx context.Context, id int64) (string, error) {
	var hash string
	err := r.db.QueryRow(ctx, "SELECT password FROM users WHERE user_id=$1 AND status=1 FOR UPDATE", id).Scan(&hash)
	return hash, err
}

func (r *Accounts) SaveCheck(ctx context.Context, id int64, action []byte) error {
	_, err := r.db.Exec(ctx, "INSERT INTO password_checks VALUES($1,$2,now()+interval '5 minutes')", action, id)
	return err
}

func (r *Accounts) SetPassword(ctx context.Context, id int64, password string) error {
	if _, err := r.db.Exec(ctx, "UPDATE users SET password=$1 WHERE user_id=$2", password, id); err != nil {
		return err
	}
	if _, err := r.db.Exec(ctx, "DELETE FROM password_checks WHERE user_id=$1", id); err != nil {
		return err
	}
	_, err := r.db.Exec(ctx, "DELETE FROM reset_codes WHERE user_id=$1", id)
	return err
}

func (r *Accounts) LockByEmail(ctx context.Context, email string) (int64, string, string, error) {
	var id int64
	var name, address string
	err := r.db.QueryRow(ctx, "SELECT user_id,username,email FROM users WHERE lower(email)=lower($1) FOR UPDATE", email).Scan(&id, &name, &address)
	return id, name, address, err
}

func (r *Accounts) SaveCode(ctx context.Context, id int64, address string, code []byte) error {
	_, err := r.db.Exec(ctx, `INSERT INTO reset_codes VALUES($1,$2,$3,clock_timestamp()+interval '15 minutes')
 ON CONFLICT(user_id) DO UPDATE SET email=excluded.email,code_hash=excluded.code_hash,expires_at=excluded.expires_at`, id, address, code)
	return err
}

func (r *Accounts) ConsumeCode(ctx context.Context, id int64, address string, code []byte) (bool, error) {
	tag, err := r.db.Exec(ctx, `DELETE FROM reset_codes WHERE user_id=$1 AND email=$2 AND code_hash=$3 AND expires_at>clock_timestamp()`, id, address, code)
	return tag.RowsAffected() == 1, err
}

func (r *Accounts) ClearFailures(ctx context.Context, name, address string) error {
	_, err := r.db.Exec(ctx, "DELETE FROM login_failures WHERE identifier IN(lower($1),lower($2))", name, address)
	return err
}
