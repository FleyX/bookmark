package domain

import (
	"errors"
	"net/mail"
	"regexp"
	"strings"
	"unicode/utf16"

	"github.com/FleyX/bookmark/internal/apperr"
)

var (
	Disabled        = apperr.Invalid("账号已被禁用，请联系管理员")
	passwordPattern = regexp.MustCompile(`^\w{6,18}$`)
	usernamePattern = regexp.MustCompile(`^\w{1,20}$`)
)

func ValidEmail(address string) bool {
	parsed, err := mail.ParseAddress(address)
	return err == nil && parsed.Address == address
}

func ValidateRegistration(name, email, password string) error {
	switch {
	case strings.TrimSpace(name) == "":
		return apperr.Invalid("用户名不能为空")
	case !usernamePattern.MatchString(name):
		return apperr.Invalid("用户名为1-20位数字、字母或下划线")
	case strings.TrimSpace(password) == "":
		return apperr.Invalid("密码不能为空")
	case !passwordPattern.MatchString(password):
		return apperr.Invalid("密码为6-18位组合")
	case strings.TrimSpace(email) == "":
		return apperr.Invalid("邮箱不能为空")
	case len([]rune(email)) > 40:
		return apperr.Invalid("邮箱最长40位")
	case !ValidEmail(email):
		return apperr.Invalid("请输入正确的邮箱")
	}
	return nil
}

func ValidateInitialPassword(password string) error {
	if !passwordPattern.MatchString(password) {
		return errors.New("首次启动请设置 INITIAL_ADMIN_PASSWORD（6 到 18 位字母、数字或下划线）")
	}
	return nil
}

// Java String.length counts UTF-16 units, including two for supplementary characters.
func exceedsUnits(s string, limit int) bool {
	for _, r := range s {
		limit -= utf16.RuneLen(r)
		if limit < 0 {
			return true
		}
	}
	return false
}

func ValidateProfile(name, email string) error {
	switch {
	case strings.TrimSpace(name) == "":
		return apperr.Invalid("用户名不能为空")
	case !usernamePattern.MatchString(name):
		return apperr.Invalid("用户名为1-20位字母、数字或下划线组合")
	case strings.TrimSpace(email) == "":
		return apperr.Invalid("邮箱不能为空")
	case exceedsUnits(email, 40):
		return apperr.Invalid("邮箱最多40个字符")
	case !ValidEmail(email):
		return apperr.Invalid("请输入有效邮箱地址")
	}
	return nil
}

func ValidateNewUser(name, email, password string) error {
	if err := ValidateProfile(name, email); err != nil {
		return err
	}
	if strings.TrimSpace(password) == "" {
		return apperr.Invalid("密码不能为空")
	}
	if !passwordPattern.MatchString(password) {
		return apperr.Invalid("密码为6-18位组合")
	}
	return nil
}

func ValidateStatus(status int) error {
	if status != 0 && status != 1 {
		return apperr.Invalid("用户状态非法")
	}
	return nil
}

func CheckRemoval(enabledAdmin, other bool) error {
	if enabledAdmin && !other {
		return apperr.Rule("系统至少需要保留一个可登录的管理员")
	}
	return nil
}

// The 1.6.0 profile form is stricter than registration.
var renamePattern = regexp.MustCompile("^[a-zA-Z0-9]{1,10}$")

func ValidateRename(name string) error {
	if strings.TrimSpace(name) == "" {
		return apperr.Invalid("不能为空")
	}
	if !renamePattern.MatchString(name) {
		return apperr.Invalid("用户名为1-10位的数字或字母组合")
	}
	return nil
}

var (
	alphanumeric = regexp.MustCompile(`^[a-zA-Z0-9]{6,20}$`)
	digit        = regexp.MustCompile(`[0-9]`)
	letter       = regexp.MustCompile(`[a-zA-Z]`)
)

func ValidateChange(password string) error {
	if strings.TrimSpace(password) == "" {
		return apperr.Invalid("不能为空")
	}
	if !alphanumeric.MatchString(password) || !digit.MatchString(password) || !letter.MatchString(password) {
		return apperr.Invalid("密码为6-20位数字和字母组合")
	}
	return nil
}

func ValidateReset(password string) error {
	if !passwordPattern.MatchString(password) {
		return apperr.Invalid("密码为6-18位数字、字母或下划线")
	}
	return nil
}

func ValidateEmailChange(old *string, email string) error {
	switch {
	case old == nil:
		return apperr.Invalid("参数不为空")
	case strings.TrimSpace(email) == "":
		return apperr.Invalid("请输入邮箱")
	case len([]rune(email)) > 40:
		return apperr.Invalid("邮箱最多40个字符")
	case !ValidEmail(email):
		return apperr.Invalid("请输入有效邮箱地址")
	}
	return nil
}

func (l Login) Check(password string, attempts int) error {
	if attempts > 5 {
		return apperr.Invalid("您已连续输错密码5次，请30分钟后再试，或联系管理员处理")
	}
	if !Matches(l.Hash, password) {
		return apperr.Invalid("账号密码错误")
	}
	if !l.Enabled {
		return Disabled
	}
	return nil
}

func (i Identity) ValidateEmail() error {
	if strings.TrimSpace(i.Email) == "" || len([]rune(i.Email)) > 40 {
		return apperr.Invalid("首次 GitHub 登录需要公开邮箱，长度不超过40位")
	}
	return nil
}

func (i Identity) CanLink(linked int64, enabled bool) error {
	if linked > 0 && linked != i.ID {
		return apperr.Invalid("该邮箱已绑定其他 GitHub 账号")
	}
	if !enabled {
		return Disabled
	}
	return nil
}

const AvatarLimit = 200 * 1024

var imageName = regexp.MustCompile(`(?i)^.+\.(png|jpe?g|gif|webp|bmp|ico|avif)$`)

func ImageName(name string) bool { return imageName.MatchString(name) }

func ValidateAvatar(name string, size int) error {
	if size > AvatarLimit {
		return apperr.Invalid("文件大小超过限制")
	}
	if size == 0 || !ImageName(name) {
		return apperr.Invalid("请选择有效的头像图片")
	}
	return nil
}
