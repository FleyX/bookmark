package bookmarks

import (
	"regexp"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

const (
	maxSyncNodes = 10000
	keepApp      = "KEEP_APP"
	keepBrowser  = "KEEP_BROWSER"
)

var (
	syncUUID          = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-5][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`)
	fingerprintFormat = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

type SyncInput struct {
	PairID, ProfileUUID, ChromeRootID                      string
	AppRootBookmarkID                                      *int64
	ChromeTree                                             []*ChromeNode
	CopyAssociations                                       []*CopyAssociation
	ReplacementPairID, ChromeRootTitle, ChromeRootParentID *string
	Direction, Fingerprint, OperationID, Revision          string
	ReceiptOnly                                            bool
	ConfirmationID, FinalizeOperationID                    string
	Tree                                                   []*SubmittedNode
}

type ChromeNode struct {
	ID         string
	Title, URL *string
	Children   []*ChromeNode
}

type SubmittedNode struct {
	AppID                *int64
	ChromeID, Title, URL *string
	Children             []*SubmittedNode
}

type CopyAssociation struct {
	AppBookmarkID            *int64
	ChromeID, ChromeParentID string
}

// Form validation runs before business validation, as with @Valid in 1.6.
func idError(value, label string, uuid bool) string {
	if strings.TrimSpace(value) == "" {
		return label + "不能为空"
	}
	if uuid && !syncUUID.MatchString(value) {
		return label + "格式不正确"
	}
	if !uuid && javaLength(value) > 255 {
		return label + "不能超过 255 个字符"
	}
	return ""
}

func javaLength(value string) int {
	n := 0
	for _, r := range value {
		n += utf16.RuneLen(r)
	}
	return n
}

func (in *SyncInput) FormError(action string) string {
	if msg := idError(in.PairID, "配对 id ", true); msg != "" {
		return msg
	}
	if msg := idError(in.ProfileUUID, "Chrome 配置文件 id ", true); msg != "" {
		return msg
	}
	if action == "apply" {
		if strings.TrimSpace(in.Revision) == "" {
			return "应用侧修订号不能为空"
		}
		if javaLength(in.Revision) > 64 {
			return "应用侧修订号格式不正确"
		}
		if msg := idError(in.OperationID, "同步操作 id ", true); msg != "" {
			return msg
		}
		if in.Tree == nil {
			return "同步子树不能为空"
		}
		if msg := submittedFormError(in.Tree); msg != "" {
			return msg
		}
		return in.copyFormError()
	}
	if action == "overwrite/finalize" {
		if msg := idError(in.ConfirmationID, "确认操作 id ", true); msg != "" {
			return msg
		}
		if msg := idError(in.FinalizeOperationID, "完成操作 id ", true); msg != "" {
			return msg
		}
		if in.Tree == nil {
			return "同步子树不能为空"
		}
		return submittedFormError(in.Tree)
	}
	if msg := idError(in.ChromeRootID, "Chrome 根目录 id ", false); msg != "" {
		return msg
	}
	if in.AppRootBookmarkID == nil {
		return "应用根目录 id 不能为空"
	}
	if *in.AppRootBookmarkID <= 0 {
		return "应用根目录 id 必须为正数"
	}
	if action == "unpair" {
		return ""
	}
	if in.ChromeTree == nil {
		return "Chrome 子树不能为空"
	}
	// Only the top level of ChromeNode is annotated @Valid.
	for _, n := range in.ChromeTree {
		if n == nil {
			continue
		}
		if msg := idError(n.ID, "Chrome 节点 id ", false); msg != "" {
			return msg
		}
		if n.Title == nil {
			return "Chrome 节点标题不能为空"
		}
	}
	if action == "merge" {
		return in.copyFormError()
	}
	if in.ReplacementPairID != nil && !syncUUID.MatchString(*in.ReplacementPairID) {
		return "待替换配对 id 格式不正确"
	}
	if in.ChromeRootTitle == nil {
		return "Chrome 根目录标题不能为空"
	}
	if javaLength(*in.ChromeRootTitle) > 2000 {
		return "Chrome 根目录标题不能超过 2000 个字符"
	}
	if in.ChromeRootParentID == nil {
		return "Chrome 根目录位置不能为空"
	}
	if javaLength(*in.ChromeRootParentID) > 255 {
		return "Chrome 根目录位置不能超过 255 个字符"
	}
	if strings.TrimSpace(in.Direction) == "" {
		return "覆盖方向不能为空"
	}
	if in.Direction != keepApp && in.Direction != keepBrowser {
		return "覆盖方向不正确"
	}
	if action == "overwrite/confirm" {
		if strings.TrimSpace(in.Fingerprint) == "" {
			return "预览指纹不能为空"
		}
		if !fingerprintFormat.MatchString(in.Fingerprint) {
			return "预览指纹格式不正确"
		}
		return idError(in.OperationID, "确认操作 id ", true)
	}
	return ""
}

func submittedFormError(nodes []*SubmittedNode) string {
	for _, n := range nodes {
		if n == nil {
			continue
		}
		if n.AppID != nil && *n.AppID <= 0 {
			return "应用书签 id 必须为正数"
		}
		if n.ChromeID != nil && javaLength(*n.ChromeID) > 255 {
			return "Chrome 节点 id 不能超过 255 个字符"
		}
		if n.Title == nil {
			return "书签标题不能为空"
		}
		if msg := submittedFormError(n.Children); msg != "" {
			return msg
		}
	}
	return ""
}

func validateChrome(nodes []*ChromeNode, parent string, parents map[string]string, depth int) error {
	if nodes != nil && depth > 100 {
		return Error("Chrome 目录层级过深，无法保存")
	}
	for _, n := range nodes {
		if n == nil || strings.TrimSpace(n.ID) == "" {
			return Error("Chrome 节点 id 不能为空")
		}
		if javaLength(n.ID) > 255 {
			return Error("Chrome 节点 id 超过数据库长度限制")
		}
		if _, ok := parents[n.ID]; ok {
			return Error("Chrome 子树存在重复节点 id：" + n.ID)
		}
		parents[n.ID] = parent
		if n.Title == nil {
			return Error("Chrome 节点标题不能为空")
		}
		if utf8.RuneCountInString(*n.Title) > 2000 {
			return Error("Chrome 节点标题超过数据库长度限制：" + *n.Title)
		}
		if n.URL == nil && n.Children == nil {
			n.Children = []*ChromeNode{}
		}
		if n.URL != nil {
			if len(n.Children) > 0 {
				return Error("Chrome 书签节点不能包含子节点：" + *n.Title)
			}
			if len(*n.URL) > 65535 {
				return Error("Chrome 书签网址超过数据库长度限制：" + *n.Title)
			}
		}
		if err := validateChrome(n.Children, n.ID, parents, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func (in *SyncInput) copyFormError() string {
	for _, c := range in.CopyAssociations {
		if c == nil {
			continue
		}
		if c.AppBookmarkID == nil {
			return "应用书签 id 不能为空"
		}
		if *c.AppBookmarkID <= 0 {
			return "应用书签 id 必须为正数"
		}
		if msg := idError(c.ChromeID, "Chrome 节点 id ", false); msg != "" {
			return msg
		}
		if msg := idError(c.ChromeParentID, "Chrome 父目录 id ", false); msg != "" {
			return msg
		}
	}
	return ""
}
