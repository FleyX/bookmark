package bookmarks

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// SyncNode distinguishes an unassigned ID, a leaf (children:null) and an
// empty folder (url:null, children:[]). These distinctions also enter hashes.
type SyncNode struct {
	AppID    *int64      `json:"appId"`
	ChromeID *string     `json:"chromeId"`
	Title    string      `json:"title"`
	URL      *string     `json:"url"`
	Children []*SyncNode `json:"children"`
}

type affectedProfile struct {
	ProfileUUID string `json:"profileUuid"`
	PairID      string `json:"pairId"`
	Root        int64  `json:"appRootBookmarkId"`
}

type syncPair struct {
	affectedProfile
	ChromeRoot, Path, LastID string
	Receipt                  json.RawMessage
}

type syncSession struct {
	ctx                 context.Context
	tx                  pgx.Tx
	owner               int64
	in                  *SyncInput
	pair                *syncPair
	rootPath, rootTitle string
	tree                []*SyncNode
	current             map[int64]*SyncNode
	mappings            map[int64]string
	sorts               map[int64]int64
	paths               map[int64]string
	parents             map[string]string
	affected            []affectedProfile
	changed, moved      bool
}

func (s Service) Sync(ctx context.Context, owner int64, action string, in *SyncInput) (any, error) {
	request := *in
	in = &request
	ss := &syncSession{ctx: ctx, owner: owner, in: in, affected: []affectedProfile{}}
	switch action {
	case "state":
		if strings.TrimSpace(in.OperationID) != "" && !syncUUID.MatchString(in.OperationID) {
			return nil, Error("同步操作 id 格式不正确")
		}
		if !syncUUID.MatchString(in.PairID) || !syncUUID.MatchString(in.ProfileUUID) {
			return nil, Error("同步目录对参数格式不正确")
		}
	case "merge", "overwrite/preview", "overwrite/confirm":
		ss.parents = map[string]string{in.ChromeRootID: ""}
		if err := validateChrome(in.ChromeTree, in.ChromeRootID, ss.parents, 0); err != nil {
			return nil, err
		}
		if action == "merge" {
			in.ChromeRootParentID = nil
			in.ReplacementPairID = nil
		}
	}
	var result any
	err := s.withOwner(ctx, owner, func(tx pgx.Tx) error {
		ss.tx = tx
		var err error
		result, err = ss.run(action)
		if err == nil && ss.changed {
			return bumpVersion(ctx, tx, owner)
		}
		return err
	})
	return result, err
}

func (s *syncSession) run(action string) (any, error) {
	in := s.in
	pair := new(syncPair)
	var user int64
	// State polling normally needs no receipt. Do not fetch a large tree
	// from another owner or deserialize it for a different operation.
	overwrite := action == "overwrite/confirm" || action == "overwrite/finalize"
	err := s.tx.QueryRow(s.ctx, `SELECT user_id,profile_uuid,chrome_root_id,app_root_bookmark_id,
 COALESCE(last_operation_id,''),CASE WHEN user_id=$2 AND ($3 OR last_operation_id=$4) THEN last_operation_result END
 FROM bookmark_sync_pair WHERE pair_id=$1`, in.PairID, s.owner, overwrite, in.OperationID).
		Scan(&user, &pair.ProfileUUID, &pair.ChromeRoot, &pair.Root, &pair.LastID, &pair.Receipt)
	if err == nil {
		pair.PairID = in.PairID
		s.pair = pair
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}

	if action == "state" || action == "apply" || action == "overwrite/finalize" {
		if s.pair == nil {
			return nil, Error("同步目录对不存在")
		}
		if user != s.owner || pair.ProfileUUID != in.ProfileUUID {
			return nil, Error("同步目录对与当前账号或 Chrome 配置文件不匹配")
		}
		in.AppRootBookmarkID = &pair.Root
		in.ChromeRootID = pair.ChromeRoot
	} else if s.pair != nil && (user != s.owner || pair.ProfileUUID != in.ProfileUUID || pair.ChromeRoot != in.ChromeRootID || pair.Root != *in.AppRootBookmarkID) {
		return nil, Error("配对标识已绑定到其他目录或账号")
	}
	switch action {
	case "apply":
		r, err := s.accepted()
		if err != nil {
			return nil, err
		}
		if r != nil {
			return r.response(true), nil
		}
		in.ReplacementPairID, in.ChromeRootParentID = nil, nil
	case "unpair":
		return nil, s.removePair(in.PairID)
	case "overwrite/confirm":
		if result, err := s.lookupConfirmation(); err != nil || result != nil {
			return result, err
		}
	case "overwrite/finalize":
		return s.finalize()
	}
	if err := s.loadRoot(); err != nil {
		return nil, err
	}
	if action != "state" && action != "apply" {
		if err := s.checkScope(action); err != nil {
			return nil, err
		}
	}
	if err := s.loadTree(); err != nil {
		return nil, err
	}
	switch action {
	case "state":
		return s.state()
	case "apply":
		return s.apply()
	case "merge":
		return s.merge()
	case "overwrite/preview":
		return s.preview(), nil
	case "overwrite/confirm":
		return s.confirm()
	}
	return nil, invalidRequest
}

func (s *syncSession) loadRoot() error {
	var kind int
	err := s.tx.QueryRow(s.ctx, `SELECT path||'.'||bookmark_id,name,type FROM bookmark WHERE user_id=$1 AND bookmark_id=$2`, s.owner, *s.in.AppRootBookmarkID).Scan(&s.rootPath, &s.rootTitle, &kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return Error("应用同步目录不存在或无权访问")
	}
	if err == nil && kind != 1 {
		return Error("所选应用书签不是目录")
	}
	return err
}

func (s *syncSession) checkScope(action string) error {
	in := s.in
	if in.ReplacementPairID != nil && *in.ReplacementPairID == in.PairID {
		return Error("新配对不能复用待替换配对 id")
	}
	rows, err := s.tx.Query(s.ctx, `SELECT p.profile_uuid,p.pair_id,p.chrome_root_id,b.bookmark_id,b.path||'.'||b.bookmark_id
 FROM bookmark_sync_pair p JOIN bookmark b ON b.user_id=p.user_id AND b.bookmark_id=p.app_root_bookmark_id
 WHERE p.user_id=$1 AND p.pair_id<>$2 ORDER BY p.profile_uuid COLLATE "C",p.pair_id COLLATE "C"`, s.owner, in.PairID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var peers []string
	for rows.Next() {
		var p syncPair
		if err := rows.Scan(&p.ProfileUUID, &p.PairID, &p.ChromeRoot, &p.Root, &p.Path); err != nil {
			return err
		}
		if in.ReplacementPairID != nil && p.PairID == *in.ReplacementPairID {
			if p.ProfileUUID != in.ProfileUUID {
				return Error("待替换配对与当前 Chrome 配置文件不匹配")
			}
			continue
		}
		overlaps := strings.HasPrefix(p.Path+".", s.rootPath+".") || strings.HasPrefix(s.rootPath+".", p.Path+".")
		if p.ProfileUUID == in.ProfileUUID {
			peers = append(peers, p.PairID)
			if p.ChromeRoot == in.ChromeRootID {
				return Error("该 Chrome 目录已建立同步配对")
			}
			if action == "merge" && p.Root == *in.AppRootBookmarkID {
				return Error("该应用目录已在该 Chrome 配置文件建立同步配对")
			}
			if overlaps {
				return Error("同步目录范围重叠，请先移开重叠目录")
			}
			// The submitted Chrome subtree and previously bound nodes are the
			// ancestry evidence available to the server. The plugin also checks live paths.
			if _, ok := s.parents[p.ChromeRoot]; ok || (in.ChromeRootParentID != nil && *in.ChromeRootParentID == p.ChromeRoot) {
				return Error("同步目录范围重叠，请先移开重叠目录")
			}
		} else if overlaps {
			s.affected = append(s.affected, p.affectedProfile)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	// The owner lock keeps the verified peer list stable. Plan for the actual
	// array lengths so PostgreSQL can hash large ANY lists instead of testing
	// each mapping against every submitted Chrome ID in a generic plan.
	if len(peers) > 0 {
		ids := make([]string, 0, len(s.parents))
		for id := range s.parents {
			ids = append(ids, id)
		}
		var conflict bool
		err = s.tx.QueryRow(s.ctx, `SELECT EXISTS(SELECT FROM bookmark_sync_item
 WHERE user_id=$1 AND pair_id=ANY($2::text[]) AND chrome_id=ANY($3::text[]))`,
			pgx.QueryExecModeExec, s.owner, peers, ids).Scan(&conflict)
		if err != nil {
			return err
		}
		if conflict {
			return Error("同步目录范围重叠，请先移开重叠目录")
		}
	}
	if action == "apply" {
		return s.checkLegacyMappings()
	}
	return nil
}

func (s *syncSession) removePair(id string) error {
	_, err := s.tx.Exec(s.ctx, "DELETE FROM bookmark_sync_pair WHERE user_id=$1 AND pair_id=$2", s.owner, id)
	return err
}

func (s *syncSession) register() error {
	in := s.in
	if s.pair != nil {
		return nil
	}
	if in.ReplacementPairID != nil {
		if err := s.removePair(*in.ReplacementPairID); err != nil {
			return err
		}
	}
	_, err := s.tx.Exec(s.ctx, `INSERT INTO bookmark_sync_pair(pair_id,user_id,profile_uuid,chrome_root_id,app_root_bookmark_id,create_time,update_time)
 VALUES($1,$2,$3,$4,$5,$6,$6)`, in.PairID, s.owner, in.ProfileUUID, in.ChromeRootID, *in.AppRootBookmarkID, time.Now().UnixMilli())
	return err
}

func childPath(path string, id int64) string { return path + "." + strconv.FormatInt(id, 10) }

// Read the entire pair once, including V33 mappings outside the current
// subtree. Keep it separate from the mutable projection used during merge.
func (s *syncSession) loadMappings() error {
	rows, err := s.tx.Query(s.ctx, `SELECT app_bookmark_id,chrome_id FROM bookmark_sync_item
 WHERE user_id=$1 AND pair_id=$2`, s.owner, s.in.PairID)
	if err != nil {
		return err
	}
	defer rows.Close()
	s.mappings = make(map[int64]string)
	for rows.Next() {
		var id int64
		var chrome string
		if err := rows.Scan(&id, &chrome); err != nil {
			return err
		}
		s.mappings[id] = chrome
	}
	return rows.Err()
}

func (s *syncSession) loadTree() error {
	if err := s.loadMappings(); err != nil {
		return err
	}
	// path uses C collation. The half-open range covers precisely the "."
	// prefix (next byte "/"), even in a generic plan with a parameterized root.
	rows, err := s.tx.Query(s.ctx, `SELECT b.bookmark_id,b.path,b.name,CASE WHEN b.type=0 THEN b.url END,b.sort
 FROM bookmark b
 WHERE b.user_id=$1 AND (b.path=$2 OR (b.path >= $2||'.' AND b.path < $2||'/')) ORDER BY b.path,b.sort,b.bookmark_id`, s.owner, s.rootPath)
	if err != nil {
		return err
	}
	defer rows.Close()
	s.current = map[int64]*SyncNode{}
	s.sorts = map[int64]int64{}
	s.paths = map[int64]string{}
	s.tree = []*SyncNode{}
	children := map[string]*[]*SyncNode{s.rootPath: &s.tree}
	for rows.Next() {
		n := new(SyncNode)
		var path string
		var sort int64
		if err := rows.Scan(&n.AppID, &path, &n.Title, &n.URL, &sort); err != nil {
			return err
		}
		id := *n.AppID
		if chrome, ok := s.mappings[id]; ok {
			n.ChromeID = &chrome
		}
		s.current[id] = n
		s.sorts[id] = sort
		s.paths[id] = path
		siblings := children[path]
		if siblings == nil {
			return staleFolder
		}
		*siblings = append(*siblings, n)
		if n.URL == nil {
			n.Children = []*SyncNode{}
			children[childPath(path, id)] = &n.Children
		}
	}
	return rows.Err()
}

func (s *syncSession) state() (any, error) {
	accepted, err := s.accepted()
	if err != nil {
		return nil, err
	}
	return map[string]any{"pairId": s.in.PairID, "revision": revision(s.tree, true), "appRevision": revision(s.tree, false), "tree": s.tree, "acceptedOperation": accepted}, nil
}

// A moved pair root keeps its identity. Drop only mappings whose destination
// now lies outside their own root, including descendants of the moved node.
func pruneMovedMappings(ctx context.Context, tx pgx.Tx, owner, id int64, path string) error {
	_, err := tx.Exec(ctx, `DELETE FROM bookmark_sync_item i USING bookmark_sync_pair p,bookmark root,bookmark b
 WHERE i.user_id=$1 AND p.user_id=i.user_id AND p.pair_id=i.pair_id
 AND root.bookmark_id=p.app_root_bookmark_id AND b.bookmark_id=i.app_bookmark_id
 AND (b.bookmark_id=$2 OR b.path=$3 OR b.path LIKE $3||'.%')
 AND NOT starts_with(b.path||'.',root.path||'.'||root.bookmark_id||'.')`, owner, id, path)
	return err
}
