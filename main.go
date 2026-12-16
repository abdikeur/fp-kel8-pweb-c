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

	// Public & Cart / Checkout
	mux.HandleFunc("GET /{$}", withSession(homeHandler))
	mux.HandleFunc("GET /menu", withSession(publicMenuHandler))
	mux.HandleFunc("/cart", withSession(cartHandler))
	mux.HandleFunc("/checkout", withSession(checkoutHandler))

	// Auth
	mux.HandleFunc("/login", withSession(loginHandler))
	mux.HandleFunc("/register", withSession(registerHandler))
	mux.HandleFunc("POST /logout", withSession(logoutHandler))

	// Member, admin, owner
	mux.HandleFunc("GET /member", requireMember(dashboard("My Account", "Members, admins and the owner can see this page.")))
	mux.HandleFunc("GET /orders", requireMember(myOrdersHandler))
	mux.HandleFunc("POST /orders/cancel", requireMember(cancelOrderHandler))

	// Admin and owner
	mux.HandleFunc("GET /manage_order", requireStaff(manageOrdersHandler))
	mux.HandleFunc("POST /manage_order/status", requireStaff(updateOrderStatusHandler))
	mux.HandleFunc("GET /manage_menu", requireStaff(menuDashboardHandler))
	mux.HandleFunc("POST /manage_menu/create", requireStaff(createMenuHandler))
	mux.HandleFunc("POST /manage_menu/update", requireStaff(updateMenuHandler))
	mux.HandleFunc("POST /manage_menu/delete", requireStaff(deleteMenuHandler))

	// Owner only
	mux.HandleFunc("GET /owner", requireOwner(ownerDashboardHandler))
	mux.HandleFunc("POST /owner/users/create", requireOwner(ownerCreateUserHandler))
	mux.HandleFunc("POST /owner/users/role", requireOwner(ownerChangeRoleHandler))
	mux.HandleFunc("POST /owner/users/delete", requireOwner(ownerDeleteUserHandler))

	// Secure JSON REST API
	mux.HandleFunc("POST /api/login", apiLoginHandler)
	mux.HandleFunc("GET /api/me", apiWithSession(apiMeHandler))
	mux.HandleFunc("POST /api/logout", apiWithSession(apiLogoutHandler))
	mux.HandleFunc("GET /api/menus", apiWithSession(apiListMenusHandler))
	mux.HandleFunc("POST /api/menus", apiRequireStaff(apiCreateMenuHandler))
	mux.HandleFunc("PUT /api/menus/{id}", apiRequireStaff(apiUpdateMenuHandler))
	mux.HandleFunc("DELETE /api/menus/{id}", apiRequireStaff(apiDeleteMenuHandler))
	mux.HandleFunc("GET /api/orders", apiRequireAuth(apiListOrdersHandler))
	mux.HandleFunc("POST /api/orders", apiWithSession(apiCreateOrderHandler))
	mux.HandleFunc("PUT /api/orders/{id}", apiRequireStaff(apiUpdateOrderStatusHandler))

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
