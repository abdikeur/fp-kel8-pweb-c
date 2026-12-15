package main

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

type AuthPage struct {
	User    Session
	Error   string
	Success string
}

// authenticate checks a username and password against the users table.
// ok=false with err=nil means "wrong username or password" (we never say which).
func authenticate(username, password string) (s Session, ok bool, err error) {
	var hash string
	err = db.QueryRow(
		"SELECT id, username, password, role FROM users WHERE username = ?", username).
		Scan(&s.UserID, &s.Username, &hash, &s.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, false, nil
	}
	if err != nil {
		return Session{}, false, err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return Session{}, false, nil
	}
	return s, true, nil
}

func loginHandler(w http.ResponseWriter, r *http.Request, s Session) {
	if s.IsLoggedIn() {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	page := AuthPage{User: s}
	if r.Method == http.MethodPost {
		ip := clientIP(r)
		if wait := loginLimiter.blocked(ip); wait > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
			w.WriteHeader(http.StatusTooManyRequests) // 429
			page.Error = "Too many failed attempts. Please wait a minute and try again."
			tpl.ExecuteTemplate(w, "login.html", page)
			return
		}

		u, ok, err := authenticate(r.FormValue("username"), r.FormValue("password"))
		if err != nil {
			log.Println(err)
			http.Error(w, "Server error", http.StatusInternalServerError)
			return
		}
		if ok {
			loginLimiter.reset(ip) // a correct login clears the counter
			dropSession(r)         // forget the old guest session
			startSession(w, u)     // brand-new token and CSRF secret
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		loginLimiter.fail(ip)
		// Deliberately vague: don't reveal which field was wrong.
		page.Error = "Incorrect username or password."
	}
	tpl.ExecuteTemplate(w, "login.html", page)
}

// Anyone can register, but only as a member. The role is never read from the form.
func registerHandler(w http.ResponseWriter, r *http.Request, s Session) {
	if s.IsLoggedIn() {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	page := AuthPage{User: s}
	if r.Method == http.MethodPost {
		username := strings.TrimSpace(r.FormValue("username"))
		fullName := strings.TrimSpace(r.FormValue("full_name"))
		phone := strings.TrimSpace(r.FormValue("phone"))
		password := r.FormValue("password")

		switch {
		case username == "" || fullName == "":
			page.Error = "Username and full name are required."
		case len(password) < 6:
			page.Error = "Password must be at least 6 characters."
		default:
			hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
			if err != nil { // bcrypt refuses passwords longer than 72 bytes
				page.Error = "Password is too long."
				break
			}
			_, err = db.Exec(
				"INSERT INTO users (username, password, full_name, phone, role) VALUES (?, ?, ?, ?, 'member')",
				username, string(hash), fullName, phone)
			switch {
			case err == nil:
				page.Success = "Account created. You can log in now."
			case mysqlErrNo(err) == 1062: // duplicate value in a UNIQUE column
				page.Error = "Username is already taken."
			default:
				log.Println(err)
				page.Error = "Could not create the account."
			}
		}
	}
	tpl.ExecuteTemplate(w, "register.html", page)
}

func logoutHandler(w http.ResponseWriter, r *http.Request, s Session) {
	endSession(w, r)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
