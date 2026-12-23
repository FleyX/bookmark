package domain

import (
	"strings"
	"testing"

	"github.com/FleyX/bookmark/internal/apperr"
)

// A disposable 1.6.0 account registered via PUT /user.
const legacyPasswordSample = "3d76f26cb32c81acc7893c90811f58b7f67b6510"

func TestCredentials(t *testing.T) {
	if !Matches(legacyPasswordSample, "Sample_123") || Matches(legacyPasswordSample, "wrong") || Matches("", "") || Matches("", "password") {
		t.Fatal("legacy password handling")
	}
	a, b := PasswordKey("pass123", "salt-a"), PasswordKey("pass123", "salt-b")
	if a == b || !Matches(a, "pass123") || Matches(a, "bad") {
		t.Fatal("new password handling")
	}
}

func TestLoginRestrictions(t *testing.T) {
	l := Login{Hash: legacyPasswordSample}
	if err := l.Check("Sample_123", 1); err != Disabled {
		t.Fatal(err)
	}
	if err := l.Check("wrong", 1); err != apperr.Invalid("账号密码错误") {
		t.Fatal(err)
	}
	l.Enabled = true
	if err := l.Check("Sample_123", 5); err != nil {
		t.Fatal(err)
	}
	if err := l.Check("Sample_123", 6); err != apperr.Invalid("您已连续输错密码5次，请30分钟后再试，或联系管理员处理") {
		t.Fatal(err)
	}
}

func TestManagementRules(t *testing.T) {
	for _, tc := range []struct{ enabled, other, blocked bool }{
		{false, false, false}, {false, true, false}, {true, true, false}, {true, false, true},
	} {
		err := CheckRemoval(tc.enabled, tc.other)
		if (err != nil) != tc.blocked {
			t.Errorf("%+v: %v", tc, err)
		}
	}
	if err := ValidateNewUser("admin_1", "a@example.invalid", "User_123"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateProfile("admin_1", strings.Repeat("😀", 17)+"@test.invalid"); err != apperr.Invalid("邮箱最多40个字符") {
		t.Fatal(err)
	}
	if ValidateStatus(0) != nil || ValidateStatus(1) != nil || ValidateStatus(2) == nil {
		t.Fatal("invalid account status rule")
	}
}

func TestProfileRules(t *testing.T) {
	if err := ValidateRegistration("profile_A", "a@test.invalid", "Sample_123"); err != nil {
		t.Fatal(err)
	}
	if ValidateRename("profile_A") == nil {
		t.Fatal("profile form must reject underscores")
	}
	if ValidateAvatar("photo.PNG", AvatarLimit) != nil || ValidateAvatar("a.png", 0) == nil || ValidateAvatar("a.html", 1) == nil || ValidateAvatar("a.png", AvatarLimit+1) == nil {
		t.Fatal("avatar validation")
	}
}
