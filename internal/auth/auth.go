package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

const CookieName = "panel_session"

type Session struct {
	Token     string
	User      string
	ExpiresAt time.Time
}

type Manager struct {
	user     string
	pass     string
	secret   []byte
	mu       sync.Mutex
	sessions map[string]Session
	ttl      time.Duration
}

func New(user, pass, secret string) *Manager {
	return &Manager{
		user:     user,
		pass:     pass,
		secret:   []byte(secret),
		sessions: map[string]Session{},
		ttl:      24 * time.Hour,
	}
}

func (m *Manager) Login(username, password string) (Session, error) {
	if !hmac.Equal([]byte(username), []byte(m.user)) || !hmac.Equal([]byte(password), []byte(m.pass)) {
		return Session{}, fmt.Errorf("invalid credentials")
	}
	token, err := randomToken(32)
	if err != nil {
		return Session{}, err
	}
	sess := Session{Token: token, User: username, ExpiresAt: time.Now().Add(m.ttl)}
	m.mu.Lock()
	m.sessions[token] = sess
	m.mu.Unlock()
	return sess, nil
}

func (m *Manager) Logout(token string) {
	m.mu.Lock()
	delete(m.sessions, token)
	m.mu.Unlock()
}

func (m *Manager) Validate(token string) (Session, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sess, ok := m.sessions[token]
	if !ok || time.Now().After(sess.ExpiresAt) {
		if ok {
			delete(m.sessions, token)
		}
		return Session{}, false
	}
	return sess, true
}

func (m *Manager) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/health" || r.URL.Path == "/api/login" {
			next.ServeHTTP(w, r)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		c, err := r.Cookie(CookieName)
		if err != nil || c.Value == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		if _, ok := m.Validate(c.Value); !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func SetSessionCookie(w http.ResponseWriter, token string, ttl time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(ttl.Seconds()),
	})
}

func ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
	})
}

func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// Sign is unused helper reserved for future JWT; keep hmac import used.
func (m *Manager) Sign(payload string) string {
	mac := hmac.New(sha256.New, m.secret)
	_, _ = mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
