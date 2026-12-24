package repository

import (
	"context"

	"github.com/FleyX/bookmark/internal/bookmarks/domain"
)

// C collation makes this half-open range cover precisely the "." prefix
// even with a generic plan and a parameterized root.
func (s Store) WalkSubtree(ctx context.Context, owner int64, path string, visit func(domain.Node) error) error {
	rows, err := s.db.Query(ctx, `SELECT bookmark_id,path,name,type,url,sort FROM bookmark
 WHERE user_id=$1 AND (path=$2 OR (path >= $2||'.' AND path < $2||'/')) ORDER BY path,sort,bookmark_id`, owner, path)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var n domain.Node
		if err := rows.Scan(&n.ID, &n.Path, &n.Name, &n.Type, &n.URL, &n.Sort); err != nil {
			return err
		}
		if err := visit(n); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (s Store) Replace(ctx context.Context, owner int64, n domain.Node) (bool, error) {
	tag, err := s.db.Exec(ctx, `UPDATE bookmark SET path=$3,sort=$4,name=$5,url=$6,
 search_key=CASE WHEN name<>$5 OR url<>$6 THEN $7 ELSE search_key END
 WHERE user_id=$1 AND bookmark_id=$2 AND (path<>$3 OR sort<>$4 OR name<>$5 OR url<>$6)`, owner, n.ID, n.Path, n.Sort, n.Name, n.URL, n.SearchKey)
	return tag.RowsAffected() > 0, err
}
