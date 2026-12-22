package bookmarks

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"hash"
)

// Reproduce Java's byte stream, including -1 for null and 0 for empty.
// Existing clients keep these revisions across server upgrades.
type syncDigest struct{ hash.Hash }

func (d syncDigest) number(n int64) {
	var buf [4]byte
	binary.BigEndian.PutUint32(buf[:], uint32(n))
	d.Write(buf[:])
}
func (d syncDigest) str(v string) { d.number(int64(len(v))); d.Write([]byte(v)) }
func (d syncDigest) optional(v *string) {
	if v == nil {
		d.number(-1)
	} else {
		d.str(*v)
	}
}
func (d syncDigest) result() string { return hex.EncodeToString(d.Sum(nil)) }

func revision(tree []*SyncNode, withChrome bool) string {
	d := syncDigest{sha256.New()}
	if withChrome {
		d.Write([]byte("bookmark-sync-v1"))
	} else {
		d.Write([]byte("bookmark-sync-app-v1"))
	}
	d.nodes(tree, withChrome)
	return d.result()
}
func (d syncDigest) nodes(tree []*SyncNode, withChrome bool) {
	if tree == nil {
		d.number(-1)
		return
	}
	d.number(int64(len(tree)))
	for _, n := range tree {
		d.number(*n.AppID)
		if withChrome {
			d.optional(n.ChromeID)
		}
		if n.URL == nil {
			d.number(1)
		} else {
			d.number(0)
		}
		d.str(n.Title)
		d.optional(n.URL)
		d.nodes(n.Children, withChrome)
	}
}
func (d syncDigest) chrome(tree []*ChromeNode) {
	if tree == nil {
		d.number(-1)
		return
	}
	d.number(int64(len(tree)))
	for _, n := range tree {
		d.str(n.ID)
		d.optional(n.Title)
		d.optional(n.URL)
		d.chrome(n.Children)
	}
}

func chromeHash(tree []*ChromeNode) string {
	d := syncDigest{sha256.New()}
	d.Write([]byte("bookmark-sync-chrome-input-v1"))
	d.chrome(tree)
	return d.result()
}

func (s *syncSession) fingerprint(appRevision string) string {
	in := s.in
	d := syncDigest{sha256.New()}
	d.str("bookmark-sync-overwrite-v1")
	d.number(s.owner)
	d.str(in.PairID)
	d.optional(in.ReplacementPairID)
	d.str(in.ProfileUUID)
	d.str(in.ChromeRootID)
	d.optional(in.ChromeRootTitle)
	d.optional(in.ChromeRootParentID)
	d.number(*in.AppRootBookmarkID)
	d.str(s.rootPath)
	d.str(s.rootTitle)
	d.str(in.Direction)
	d.str(appRevision)
	d.chrome(in.ChromeTree)
	d.number(int64(len(s.affected)))
	for _, p := range s.affected {
		d.str(p.ProfileUUID)
		d.str(p.PairID)
		d.number(p.Root)
	}
	return d.result()
}
