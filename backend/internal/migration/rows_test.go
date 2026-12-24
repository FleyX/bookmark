package migration

import (
	"strings"
	"testing"
)

func TestLegacyCredentials(t *testing.T) {
	for _, github := range []int64{-1, 123} {
		if !validLegacyCredentials(github, "") || !validLegacyCredentials(github, strings.Repeat("a", 40)) {
			t.Errorf("rejected valid credentials for github ID %d", github)
		}
		if validLegacyCredentials(github, " ") || validLegacyCredentials(github, "bad") {
			t.Errorf("accepted malformed credentials for github ID %d", github)
		}
	}
	for _, github := range []int64{-2, 0} {
		if validLegacyCredentials(github, "") {
			t.Errorf("accepted invalid github ID %d", github)
		}
	}
}
