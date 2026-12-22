package bookmarks

import "context"

// RefreshIcons requeues only missing icons. A pending request stays coalesced.
func (s Service) RefreshIcons(ctx context.Context, owner int64, all bool) error {
	_, err := s.DB.Exec(ctx, `UPDATE bookmark SET icon_pending=true WHERE ($1 OR user_id=$2)
 AND type=0 AND icon='' AND NOT icon_pending AND url ~* '^https?://'`, all, owner)
	return err
}
