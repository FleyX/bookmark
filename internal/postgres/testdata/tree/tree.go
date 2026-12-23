package tree

import (
	"context"

	"github.com/jackc/pgx/v5"
)

type Tree struct{ Tx pgx.Tx }

func (tree Tree) CreateFolder(ctx context.Context, owner int64) (int64, error) {
	var id int64
	err := tree.Tx.QueryRow(ctx, `INSERT INTO bookmark(user_id,path,type,name,url,sort,search_key,add_time,create_time)
 VALUES ($1,'',1,'测试目录','',1,'',0,0) RETURNING bookmark_id`, owner).Scan(&id)
	return id, err
}
