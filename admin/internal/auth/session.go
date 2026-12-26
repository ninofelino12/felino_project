package auth

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"sync"
	"time"
)

type Session struct {
	UserID int
	Expiry time.Time
}

type Store struct {
	mu   sync.Mutex
	data map[string]Session
}

func NewStore() *Store {
	return &Store{data: map[string]Session{}}
}

func (s *Store) Create(userID int) string {
	b := make([]byte, 16)
	rand.Read(b)
	token := hex.EncodeToString(b)
	s.mu.Lock()
	s.data[token] = Session{UserID: userID, Expiry: time.Now().Add(24 * time.Hour)}
	s.mu.Unlock()
	return token
}

func (s *Store) Get(token string) (int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.data[token]
	if !ok || time.Now().After(sess.Expiry) {
		delete(s.data, token)
		return 0, false
	}
	return sess.UserID, true
}

func (s *Store) Delete(token string) {
	s.mu.Lock()
	delete(s.data, token)
	s.mu.Unlock()
}

func CookieName() string { return "admin_session" }

func SetCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName(),
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func ClearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName(),
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
	})
}
