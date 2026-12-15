package main

import (
	"html/template"
	"log"
	"net/http"
	"time"
)

var tpl = template.Must(template.ParseGlob("templates/*.html"))

func main() {
	connectDB()
	defer db.Close()

	go cleanupSessions()

	mux := http.NewServeMux()

	// Everyone (guests included)
	mux.HandleFunc("GET /{$}", withSession(homeHandler))
	mux.HandleFunc("/login", withSession(loginHandler))
	mux.HandleFunc("/register", withSession(registerHandler))
	mux.HandleFunc("POST /logout", withSession(logoutHandler))

	// Member, admin, owner
	mux.HandleFunc("GET /member", requireMember(dashboard("My Account", "Members, admins and the owner can see this page.")))

	// Admin and owner
	mux.HandleFunc("GET /admin", requireStaff(dashboard("Admin Area", "Only admins and the owner can see this page.")))

	// Owner only
	// Owner only
	mux.HandleFunc("GET /owner", requireOwner(ownerDashboardHandler))
	mux.HandleFunc("POST /owner/users/create", requireOwner(ownerCreateUserHandler))
	mux.HandleFunc("POST /owner/users/role", requireOwner(ownerChangeRoleHandler))
	mux.HandleFunc("POST /owner/users/delete", requireOwner(ownerDeleteUserHandler))

	srv := &http.Server{
		Addr:              ":8080",
		Handler:           securityHeaders(limitBody(mux)),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Println("Server running at http://localhost:8080")
	log.Fatal(srv.ListenAndServe())
}
