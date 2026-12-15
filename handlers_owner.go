package main

import (
	"log"
	"net/http"
	"strconv"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

type ManagedUser struct {
	ID        int
	Username  string
	FullName  string
	Phone     string
	Role      string
	CreatedAt string
}

type OwnerDashboardPage struct {
	User    Session
	Users   []ManagedUser
	Message string
	Success bool
}

func renderOwnerDashboard(w http.ResponseWriter, s Session, msg string, success bool) {
	rows, err := db.Query(`
		SELECT id, username, full_name, phone, role, DATE_FORMAT(created_at, '%Y-%m-%d %H:%i')
		FROM users
		ORDER BY FIELD(role, 'owner', 'admin', 'member'), id ASC`)
	if err != nil {
		log.Println(err)
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	page := OwnerDashboardPage{
		User:    s,
		Message: msg,
		Success: success,
	}
	for rows.Next() {
		var u ManagedUser
		if err := rows.Scan(&u.ID, &u.Username, &u.FullName, &u.Phone, &u.Role, &u.CreatedAt); err != nil {
			log.Println(err)
			http.Error(w, "Server error", http.StatusInternalServerError)
			return
		}
		page.Users = append(page.Users, u)
	}
	tpl.ExecuteTemplate(w, "dashboard_owner.html", page)
}

func ownerDashboardHandler(w http.ResponseWriter, r *http.Request, s Session) {
	renderOwnerDashboard(w, s, "", false)
}

func ownerCreateUserHandler(w http.ResponseWriter, r *http.Request, s Session) {
	username := strings.TrimSpace(r.FormValue("username"))
	fullName := strings.TrimSpace(r.FormValue("full_name"))
	phone := strings.TrimSpace(r.FormValue("phone"))
	password := r.FormValue("password")
	role := r.FormValue("role")

	switch {
	case username == "" || fullName == "":
		renderOwnerDashboard(w, s, "Username and full name are required.", false)
		return
	case len(password) < 6:
		renderOwnerDashboard(w, s, "Password must be at least 6 characters.", false)
		return
	case role != "admin" && role != "member":
		renderOwnerDashboard(w, s, "Invalid role selected.", false)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		renderOwnerDashboard(w, s, "Password is too long.", false)
		return
	}

	_, err = db.Exec(
		"INSERT INTO users (username, password, full_name, phone, role) VALUES (?, ?, ?, ?, ?)",
		username, string(hash), fullName, phone, role,
	)
	switch {
	case err == nil:
		renderOwnerDashboard(w, s, "Account "+username+" ("+role+") created.", true)
	case mysqlErrNo(err) == 1062:
		renderOwnerDashboard(w, s, "Username is already taken.", false)
	default:
		log.Println(err)
		renderOwnerDashboard(w, s, "Could not create account.", false)
	}
}

func ownerChangeRoleHandler(w http.ResponseWriter, r *http.Request, s Session) {
	id, err := strconv.Atoi(r.FormValue("id"))
	newRole := r.FormValue("role")

	if err != nil || id <= 0 {
		renderOwnerDashboard(w, s, "Invalid user ID.", false)
		return
	}
	if id == s.UserID {
		renderOwnerDashboard(w, s, "You cannot change your own owner role.", false)
		return
	}
	if newRole != "admin" && newRole != "member" {
		renderOwnerDashboard(w, s, "Role must be admin or member.", false)
		return
	}

	res, err := db.Exec("UPDATE users SET role = ? WHERE id = ? AND role <> 'owner'", newRole, id)
	if err != nil {
		log.Println(err)
		renderOwnerDashboard(w, s, "Could not update user role.", false)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		renderOwnerDashboard(w, s, "User not found or cannot be modified.", false)
		return
	}
	renderOwnerDashboard(w, s, "User role updated to "+newRole+".", true)
}

func ownerDeleteUserHandler(w http.ResponseWriter, r *http.Request, s Session) {
	id, err := strconv.Atoi(r.FormValue("id"))
	if err != nil || id <= 0 {
		renderOwnerDashboard(w, s, "Invalid user ID.", false)
		return
	}
	if id == s.UserID {
		renderOwnerDashboard(w, s, "You cannot delete your own account.", false)
		return
	}

	res, err := db.Exec("DELETE FROM users WHERE id = ? AND role <> 'owner'", id)
	if err != nil {
		log.Println(err)
		renderOwnerDashboard(w, s, "Could not delete user.", false)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		renderOwnerDashboard(w, s, "User not found or cannot be deleted.", false)
		return
	}
	renderOwnerDashboard(w, s, "User account deleted.", true)
}
