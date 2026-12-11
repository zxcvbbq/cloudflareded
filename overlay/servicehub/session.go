package servicehub

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const sessionCookie = "cfded"

// session is a logged-in browser session. Everything lives in memory.
type session struct {
	id        string
	csrf      string
	created   time.Time
	lastSeen  time.Time
}

type sessionStore struct {
	mu   sync.Mutex
	key  []byte
	sess map[string]*session
}

func newSessionStore() *sessionStore {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		// crypto/rand failure: fall back to a degraded key from process entropy.
		key = []byte(os.Getenv("HOSTNAME") + time.Now().String())
	}
	return &sessionStore{key: key, sess: map[string]*session{}}
}

func sign(store *sessionStore, id string) string {
	mac := hmac.New(sha256.New, store.key)
	mac.Write([]byte(id))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *sessionStore) validCookie(value string) (*session, bool) {
	id, sig, ok := strings.Cut(value, ".")
	if !ok {
		return nil, false
	}
	want := sign(s, id)
	if !hmac.Equal([]byte(sig), []byte(want)) {
		return nil, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sess[id]
	if !ok || time.Since(sess.created) > 12*time.Hour || time.Since(sess.lastSeen) > 2*time.Hour {
		if ok {
			delete(s.sess, id)
		}
		return nil, false
	}
	sess.lastSeen = time.Now()
	return sess, true
}

func (s *sessionStore) newSession() (*session, string) {
	id := randToken(24)
	csrf := randToken(24)
	sess := &session{id: id, csrf: csrf, created: time.Now(), lastSeen: time.Now()}
	s.mu.Lock()
	s.sess[id] = sess
	s.mu.Unlock()
	return sess, id + "." + sign(s, id)
}

func (s *sessionStore) drop(id string) {
	s.mu.Lock()
	delete(s.sess, id)
	s.mu.Unlock()
}

const csrfHeader = "X-Cfded-CSRF"

func (h *Hub) loggedIn(r *http.Request) bool {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return false
	}
	_, ok := h.sessions.validCookie(c.Value)
	return ok
}

func (h *Hub) currentSession(r *http.Request) (*session, bool) {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return nil, false
	}
	return h.sessions.validCookie(c.Value)
}

func (h *Hub) setSessionCookie(w http.ResponseWriter, value string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    value,
		Path:     "/",
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
}

// csrfValid checks the CSRF token for state-changing requests. The token
// arrives either as a header (fetch-based panel calls) or as a form field
// (plain HTML forms such as sign-out).
func (h *Hub) csrfValid(r *http.Request, sess *session) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return true
	}
	if sess == nil {
		return false
	}
	if tok := r.Header.Get(csrfHeader); tok != "" {
		return subtleEquals(tok, sess.csrf)
	}
	if tok := r.FormValue("csrf"); tok != "" {
		return subtleEquals(tok, sess.csrf)
	}
	return false
}

func subtleEquals(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var v byte
	for i := 0; i < len(a); i++ {
		v |= a[i] ^ b[i]
	}
	return v == 0
}

const maxLoginFailures = 5
const failureWindow = 10 * time.Minute

type loginLimiter struct {
	mu       sync.Mutex
	failures map[string][]time.Time
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{failures: map[string][]time.Time{}}
}

func (l *loginLimiter) blocked(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	kept := l.failures[ip][:0]
	for _, t := range l.failures[ip] {
		if now.Sub(t) < failureWindow {
			kept = append(kept, t)
		}
	}
	l.failures[ip] = kept
	return len(kept) >= maxLoginFailures
}

func (l *loginLimiter) recordFailure(ip string) {
	l.mu.Lock()
	l.failures[ip] = append(l.failures[ip], time.Now())
	l.mu.Unlock()
}

func (l *loginLimiter) reset(ip string) {
	l.mu.Lock()
	delete(l.failures, ip)
	l.mu.Unlock()
}
