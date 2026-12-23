package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Site struct{ Pool *pgxpool.Pool }

func (s Site) SaveActivity(ctx context.Context, pending map[int64]int64) error {
	ids, dates := make([]int64, 0, len(pending)), make([]int64, 0, len(pending))
	for id, ms := range pending {
		ids = append(ids, id)
		dates = append(dates, ms)
	}
	_, err := s.Pool.Exec(ctx, `UPDATE users SET last_active_time=greatest(last_active_time,to_timestamp(v.ms/1000.0)::timestamp)
 FROM unnest($1::bigint[],$2::bigint[]) v(id,ms) WHERE user_id=v.id`, ids, dates)
	return err
}

func (s Site) GlobalConfig(ctx context.Context) (map[string]string, error) {
	rows, err := s.Pool.Query(ctx, "SELECT code, value FROM global_config")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := make(map[string]string)
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, err
		}
		values[key] = value
	}
	return values, rows.Err()
}
