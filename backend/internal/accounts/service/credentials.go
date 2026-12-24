package service

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/FleyX/bookmark/internal/accounts/domain"
)

func randomID() string {
	var id [16]byte
	rand.Read(id[:])
	return hex.EncodeToString(id[:])
}

func passwordHash(password string) string { return domain.PasswordKey(password, randomID()) }
func digest(value string) []byte {
	d := sha256.Sum256([]byte(value))
	return d[:]
}

func (s *Service) mac(value string) []byte {
	h := hmac.New(sha256.New, s.config.Secret)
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
