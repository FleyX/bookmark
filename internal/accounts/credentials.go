package accounts

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

func randomID() string {
	var id [16]byte
	rand.Read(id[:])
	return hex.EncodeToString(id[:])
}

func passwordKey(password, salt string) string {
	key, err := pbkdf2.Key(sha256.New, password, []byte(salt), 600000, 32)
	if err != nil {
		panic(err)
	} // fixed, valid parameters
	return "pbkdf2-sha256$600000$" + salt + "$" + hex.EncodeToString(key)
}

func matches(stored, password string) bool {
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
		candidate = passwordKey(password, fields[2])
	}
	return hmac.Equal([]byte(candidate), []byte(stored))
}

func digest(value string) []byte {
	d := sha256.Sum256([]byte(value))
	return d[:]
}

func (s *Service) mac(value string) []byte {
	h := hmac.New(sha256.New, s.Secret)
	h.Write([]byte(value))
	return h.Sum(nil)
}

var b64 = base64.RawURLEncoding

func (s *Service) token(id int64, now, expires time.Time) string {
	claims, _ := json.Marshal(map[string]any{
		"userId": strconv.FormatInt(id, 10), "jti": randomID(), "iat": now.Unix(), "iatMs": now.UnixMilli(), "exp": expires.Unix(),
	})
	data := b64.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`)) + "." + b64.EncodeToString(claims)
	return data + "." + b64.EncodeToString(s.mac(data))
}

func (s *Service) signed(token string) bool {
	i := strings.LastIndexByte(token, '.')
	return i > 0 && hmac.Equal([]byte(token[i+1:]), []byte(b64.EncodeToString(s.mac(token[:i]))))
}
