package domain

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/pbkdf2"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

func PasswordKey(password, salt string) string {
	key, err := pbkdf2.Key(sha256.New, password, []byte(salt), 600000, 32)
	if err != nil {
		panic(err)
	} // fixed, valid parameters
	return "pbkdf2-sha256$600000$" + salt + "$" + hex.EncodeToString(key)
}

func Matches(stored, password string) bool {
	if password == "" || stored == "" {
		return false
	}
	var candidate string
	if len(stored) == 40 {
		// V33 HashUtil hashes the lowercase hexadecimal MD5 string.
		md := md5.Sum([]byte(password))
		hash := sha1.Sum([]byte(hex.EncodeToString(md[:])))
		candidate = hex.EncodeToString(hash[:])
	} else {
		fields := strings.Split(stored, "$")
		if len(fields) != 4 || fields[0] != "pbkdf2-sha256" || fields[1] != "600000" {
			return false
		}
		candidate = PasswordKey(password, fields[2])
	}
	return hmac.Equal([]byte(candidate), []byte(stored))
}
