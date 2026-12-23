package domain

import "strings"

const Overlap Error = "同步目录范围重叠，请先移开重叠目录"

// CheckScope returns the same-profile pairs whose item IDs must also be checked.
func (s *Plan) CheckScope(action string, pairs []Pair) ([]string, error) {
	in := s.In
	var peers []string
	for _, p := range pairs {
		if in.ReplacementPairID != nil && p.PairID == *in.ReplacementPairID {
			if p.ProfileUUID != in.ProfileUUID {
				return nil, Error("待替换配对与当前 Chrome 配置文件不匹配")
			}
			continue
		}
		overlaps := strings.HasPrefix(p.Path+".", s.RootPath+".") || strings.HasPrefix(s.RootPath+".", p.Path+".")
		if p.ProfileUUID == in.ProfileUUID {
			peers = append(peers, p.PairID)
			if p.ChromeRoot == in.ChromeRootID {
				return nil, Error("该 Chrome 目录已建立同步配对")
			}
			if action == "merge" && p.Root == *in.AppRootBookmarkID {
				return nil, Error("该应用目录已在该 Chrome 配置文件建立同步配对")
			}
			if overlaps {
				return nil, Overlap
			}
			// The submitted Chrome subtree and previously bound nodes are the
			// ancestry evidence available to the server. The plugin also checks live paths.
			if _, ok := s.Parents[p.ChromeRoot]; ok || (in.ChromeRootParentID != nil && *in.ChromeRootParentID == p.ChromeRoot) {
				return nil, Overlap
			}
		} else if overlaps {
			s.Affected = append(s.Affected, p.Profile)
		}
	}
	return peers, nil
}
