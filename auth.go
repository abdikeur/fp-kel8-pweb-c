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

// Session is what we remember about a visitor (kept on the server).
// Role is one of: guest, member, admin, owner.
type Session struct {
	UserID   int
	Username string
	Role     string
	CSRF     string    // secret that every state-changing request must send back
	Expires  time.Time // idle timeout: pushed forward on every request
}

func (s Session) IsLoggedIn() bool { return s.UserID != 0 }
func (s Session) IsOwner() bool    { return s.Role == "owner" }
func (s Session) IsStaff() bool    { return s.Role == "admin" || s.Role == "owner" }

func (s Session) HasRole(roles ...string) bool {
	for _, r := range roles {
		if s.Role == r {
			return true
		}
	}
	return false
}

const cookieName = "session_id"

// A session that is not used for this long is forgotten.
var sessionTTL = 30 * time.Minute

// Set SECURE_COOKIES=1 when the site runs behind HTTPS.
var secureCookies = os.Getenv("SECURE_COOKIES") == "1"

var (
	sessions   = map[string]Session{} // token -> session data
	sessionsMu sync.RWMutex           // maps are not safe for concurrent use
)

func newToken() string {
	b := make([]byte, 32)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// startSession creates a brand-new token on every call (prevents session fixation).
func startSession(w http.ResponseWriter, s Session) Session {
	token := newToken()
	s.CSRF = newToken()
	s.Expires = time.Now().Add(sessionTTL)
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
	sessionsMu.Lock() // a write lock: we may delete or extend the session
	defer sessionsMu.Unlock()
	s, ok := sessions[c.Value]
	if !ok {
		return Session{}, false
	}
	if time.Now().After(s.Expires) {
		delete(sessions, c.Value)
		return Session{}, false
	}
	s.Expires = time.Now().Add(sessionTTL) // activity keeps the session alive
	sessions[c.Value] = s
	return s, true
}

// cleanupSessions removes expired sessions that nobody came back for.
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

// dropSession forgets the session on the server only (the cookie is not touched).
func dropSession(r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		sessionsMu.Lock()
		delete(sessions, c.Value)
		sessionsMu.Unlock()
	}
}

func endSession(w http.ResponseWriter, r *http.Request) {
	dropSession(r)
	// Ask the browser to delete the cookie as well.
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1})
}

// ---------- Middleware (the "auth guard") ----------

// A protected handler receives the session as a third argument.
type protectedHandler func(w http.ResponseWriter, r *http.Request, s Session)

// csrfOK: reading is always fine; anything that changes data must carry the
// session's secret token, in a header (API) or a hidden form field (HTML).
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

// withSession: everyone gets a session. A visitor without one becomes a guest.
// A POST without the right CSRF token is refused.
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

// requireRole: guests are sent to /login; a logged-in user with the wrong role gets 403.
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
