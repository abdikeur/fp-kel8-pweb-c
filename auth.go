package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"os"
	"sync"
	"time"
)

type Session struct {
	UserID   int
	Username string
	Role     string
	CSRF     string
	Expires  time.Time
	Cart     map[int]int
}

func (s Session) IsLoggedIn() bool { return s.UserID != 0 }
func (s Session) IsOwner() bool    { return s.Role == "owner" }
func (s Session) IsStaff() bool    { return s.Role == "admin" || s.Role == "owner" }

func (s Session) CartCount() int {
	total := 0
	for _, qty := range s.Cart {
		total += qty
	}
	return total
}

func (s Session) HasRole(roles ...string) bool {
	for _, r := range roles {
		if s.Role == r {
			return true
		}
	}
	return false
}

func cloneCart(src map[int]int) map[int]int {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[int]int, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

const cookieName = "session_id"

var (
	sessionTTL    = 30 * time.Minute
	secureCookies = os.Getenv("SECURE_COOKIES") == "1"
	sessions      = map[string]Session{}
	sessionsMu    sync.RWMutex
)

func newToken() string {
	b := make([]byte, 32)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func startSession(w http.ResponseWriter, s Session) Session {
	token := newToken()
	s.CSRF = newToken()
	s.Expires = time.Now().Add(sessionTTL)
	s.Cart = cloneCart(s.Cart)

	sessionsMu.Lock()
	sessions[token] = s
	sessionsMu.Unlock()

	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   secureCookies,
		SameSite: http.SameSiteLaxMode,
	})
	return s
}

func currentSession(r *http.Request) (Session, bool) {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return Session{}, false
	}
	sessionsMu.Lock()
	defer sessionsMu.Unlock()
	s, ok := sessions[c.Value]
	if !ok || time.Now().After(s.Expires) {
		delete(sessions, c.Value)
		return Session{}, false
	}
	s.Expires = time.Now().Add(sessionTTL)
	sessions[c.Value] = s
	s.Cart = cloneCart(s.Cart)
	return s, true
}

func mutateCart(r *http.Request, fn func(cart map[int]int) map[int]int) {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return
	}
	sessionsMu.Lock()
	defer sessionsMu.Unlock()
	if s, ok := sessions[c.Value]; ok {
		if s.Cart == nil {
			s.Cart = map[int]int{}
		}
		s.Cart = fn(s.Cart)
		sessions[c.Value] = s
	}
}

func cleanupSessions() {
	for range time.Tick(time.Minute) {
		now := time.Now()
		sessionsMu.Lock()
		for token, s := range sessions {
			if now.After(s.Expires) {
				delete(sessions, token)
			}
		}
		sessionsMu.Unlock()
	}
}

func dropSession(r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		sessionsMu.Lock()
		delete(sessions, c.Value)
		sessionsMu.Unlock()
	}
}

func endSession(w http.ResponseWriter, r *http.Request) {
	dropSession(r)
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1})
}

// ---------- Middleware ----------

type protectedHandler func(w http.ResponseWriter, r *http.Request, s Session)

func csrfOK(r *http.Request, s Session) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	token := r.Header.Get("X-CSRF-Token")
	if token == "" {
		token = r.PostFormValue("csrf")
	}
	return subtle.ConstantTimeCompare([]byte(token), []byte(s.CSRF)) == 1
}

func withSession(next protectedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s, ok := currentSession(r)
		if !ok {
			s = startSession(w, Session{Role: "guest"})
		}
		if !csrfOK(r, s) {
			http.Error(w, "403 - Invalid or missing CSRF token.", http.StatusForbidden)
			return
		}
		next(w, r, s)
	}
}

func requireRole(roles ...string) func(protectedHandler) http.HandlerFunc {
	return func(next protectedHandler) http.HandlerFunc {
		return withSession(func(w http.ResponseWriter, r *http.Request, s Session) {
			if !s.IsLoggedIn() {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}
			if !s.HasRole(roles...) {
				http.Error(w, "403 - Access denied.", http.StatusForbidden)
				return
			}
			next(w, r, s)
		})
	}
}

var (
	requireMember = requireRole("member", "admin", "owner")
	requireStaff  = requireRole("admin", "owner")
	requireOwner  = requireRole("owner")
)
