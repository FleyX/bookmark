package domain

import (
	"strings"
	"unicode"
	"unicode/utf16"
)

// SearchKey matches the fields read by BookmarkSearchUtil. The legacy URL
// suffix is a preview only. The web index reads the complete URL separately.
func SearchKey(name, lowerName, url string, readings func(rune) []string) string {
	var full, initials strings.Builder
	ascii := false
	for _, r := range name {
		if r == ' ' {
			continue
		}
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			full.WriteRune(r)
			if !ascii {
				initials.WriteRune(r)
			}
			ascii = true
			continue
		}
		ascii = false
		if unicode.IsSpace(r) {
			continue
		}
		if unicode.Is(unicode.Han, r) {
			if py := readings(r); len(py) > 0 {
				syllable := strings.ReplaceAll(py[0], "v", "ü")
				full.WriteString(syllable)
				initials.WriteByte(syllable[0])
				continue
			}
		}
		full.WriteRune(r)
		initials.WriteRune(r)
	}
	key := lowerName + "||" + full.String() + "||" + initials.String()
	if url == "" {
		return key
	}
	units := 0
	for i, r := range url {
		units += utf16.RuneLen(r)
		if units > 50 {
			url = url[:i]
			break
		}
	}
	return key + "||" + url
}
