package service

import (
	"context"
	"time"
)

func (w *Writer) Find(ctx context.Context, id int64) (*Node, error) {
	return w.tx.store.Find(ctx, w.owner, id)
}

func (w *Writer) WalkSubtree(ctx context.Context, path string, visit func(Node) error) error {
	return w.tx.store.WalkSubtree(ctx, w.owner, path, visit)
}

// SaveNode writes one node of a reconciled subtree. The caller has already
// matched stable IDs under its locked root and supplies the final positions.
// A new node receives its ID here so its children can use the new path.
func (w *Writer) SaveNode(ctx context.Context, n *Node) error {
	n.SearchKey = SearchKey(n.Name, n.URL)
	if len(n.SearchKey) > 65535 {
		return Error("Chrome 节点搜索索引超过数据库长度限制：" + n.Name)
	}
	if n.ID == 0 {
		now := time.Now().UnixMilli()
		n.AddTime, n.CreateTime = &now, &now
		w.changed = true
		return w.tx.store.Insert(ctx, w.owner, n)
	}
	changed, err := w.tx.store.Replace(ctx, w.owner, *n)
	w.changed = w.changed || changed
	return err
}

func (w *Writer) DeleteNodes(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	w.changed = true
	return w.tx.store.Delete(ctx, w.owner, ids, nil)
}
