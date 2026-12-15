package main

import "net/http"

type DashPage struct {
	User    Session
	Title   string
	Message string
}

// dashboard returns a handler that shows a simple page. The role check
// happens in the route (requireMember / requireStaff / requireOwner).
func dashboard(title, message string) protectedHandler {
	return func(w http.ResponseWriter, r *http.Request, s Session) {
		tpl.ExecuteTemplate(w, "dashboard.html", DashPage{User: s, Title: title, Message: message})
	}
}
