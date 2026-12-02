package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

var ErrInvalidCredentials = errors.New("invalid credentials")
var ErrInvalidSession = errors.New("invalid session")

type Sessions struct {
	secret []byte
	mu     sync.RWMutex
	values map[string]string
}

func NewSessions(secret string) *Sessions {
	return &Sessions{secret: []byte(secret), values: map[string]string{}}
}

func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

func CheckPassword(password, hash string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

func (s *Sessions) Create(userID string) (string, error) {
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(random)
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(token))
	signed := token + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	s.mu.Lock()
	s.values[signed] = userID
	s.mu.Unlock()
	return signed, nil
}

func (s *Sessions) Verify(cookie string) (string, error) {
	parts := strings.Split(cookie, ".")
	if len(parts) != 2 {
		return "", ErrInvalidSession
	}
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(parts[0]))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(parts[1]), []byte(expected)) {
		return "", ErrInvalidSession
	}
	s.mu.RLock()
	userID, ok := s.values[cookie]
	s.mu.RUnlock()
	if !ok {
		return "", ErrInvalidSession
	}
	return userID, nil
}

func (s *Sessions) Delete(cookie string) {
	s.mu.Lock()
	delete(s.values, cookie)
	s.mu.Unlock()
}

func SessionCookie(token string) *http.Cookie {
	return &http.Cookie{
		Name: "session", Value: token, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: false, MaxAge: int((30 * 24 * time.Hour) / time.Second),
	}
}
