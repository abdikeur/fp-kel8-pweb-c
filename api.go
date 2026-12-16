package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
)

type apiMenuItem struct {
	ID           int    `json:"id"`
	CategoryID   int    `json:"category_id"`
	CategoryName string `json:"category_name,omitempty"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	Price        int    `json:"price"`
	IsAvailable  bool   `json:"is_available"`
}

type apiOrderRequest struct {
	Items []struct {
		MenuItemID int `json:"menu_item_id"`
		Qty        int `json:"qty"`
	} `json:"items"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if payload != nil {
		_ = json.NewEncoder(w).Encode(payload)
	}
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("unexpected trailing data")
	}
	return nil
}

func apiWithSession(next protectedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s, ok := currentSession(r)
		if !ok {
			s = startSession(w, Session{Role: "guest"})
		}
		if !csrfOK(r, s) {
			writeJSON(w, http.StatusForbidden, map[string]string{
				"error": "invalid or missing X-CSRF-Token",
			})
			return
		}
		next(w, r, s)
	}
}

func apiRequireAuth(next protectedHandler) http.HandlerFunc {
	return apiWithSession(func(w http.ResponseWriter, r *http.Request, s Session) {
		if !s.IsLoggedIn() {
			writeJSON(w, http.StatusUnauthorized, map[string]string{
				"error": "authentication required",
			})
			return
		}
		next(w, r, s)
	})
}

func apiRequireStaff(next protectedHandler) http.HandlerFunc {
	return apiRequireAuth(func(w http.ResponseWriter, r *http.Request, s Session) {
		if !s.IsStaff() {
			writeJSON(w, http.StatusForbidden, map[string]string{
				"error": "admin or owner role required",
			})
			return
		}
		next(w, r, s)
	})
}

// POST /api/login
func apiLoginHandler(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if wait := loginLimiter.blocked(ip); wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": "too many failed attempts",
		})
		return
	}

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid JSON body",
		})
		return
	}

	u, ok, err := authenticate(strings.TrimSpace(req.Username), req.Password)
	if err != nil {
		log.Println(err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "server error",
		})
		return
	}
	if !ok {
		loginLimiter.fail(ip)
		writeJSON(w, http.StatusUnauthorized, map[string]string{
			"error": "invalid credentials",
		})
		return
	}

	loginLimiter.reset(ip)
	dropSession(r)
	started := startSession(w, u)
	writeJSON(w, http.StatusOK, map[string]any{
		"user_id":    started.UserID,
		"username":   started.Username,
		"role":       started.Role,
		"csrf_token": started.CSRF,
	})
}

// GET /api/me
func apiMeHandler(w http.ResponseWriter, r *http.Request, s Session) {
	writeJSON(w, http.StatusOK, map[string]any{
		"logged_in":  s.IsLoggedIn(),
		"user_id":    s.UserID,
		"username":   s.Username,
		"role":       s.Role,
		"csrf_token": s.CSRF,
	})
}

// POST /api/logout
func apiLogoutHandler(w http.ResponseWriter, r *http.Request, s Session) {
	endSession(w, r)
	writeJSON(w, http.StatusOK, map[string]string{
		"status": "logged out",
	})
}

// GET /api/menus
func apiListMenusHandler(w http.ResponseWriter, r *http.Request, s Session) {
	rows, err := db.Query(`
		SELECT m.id, m.category_id, c.name, m.name, m.description, m.price, m.is_available
		FROM menu_items m
		JOIN categories c ON m.category_id = c.id
		WHERE m.is_available = 1
		ORDER BY c.id, m.id`)
	if err != nil {
		log.Println(err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "server error",
		})
		return
	}
	defer rows.Close()

	items := []apiMenuItem{}
	for rows.Next() {
		var it apiMenuItem
		err := rows.Scan(&it.ID, &it.CategoryID, &it.CategoryName, &it.Name, &it.Description, &it.Price, &it.IsAvailable)
		if err != nil {
			log.Println(err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{
				"error": "server error",
			})
			return
		}
		items = append(items, it)
	}
	writeJSON(w, http.StatusOK, items)
}

// POST /api/menus (admin/owner)
func apiCreateMenuHandler(w http.ResponseWriter, r *http.Request, s Session) {
	var req struct {
		CategoryID  int    `json:"category_id"`
		Name        string `json:"name"`
		Description string `json:"description"`
		Price       int    `json:"price"`
		IsAvailable *bool  `json:"is_available"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid JSON body",
		})
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	req.Description = strings.TrimSpace(req.Description)
	if req.CategoryID <= 0 || req.Name == "" || req.Price <= 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{
			"error": "category_id, name, and positive price are required",
		})
		return
	}

	avail := true
	if req.IsAvailable != nil {
		avail = *req.IsAvailable
	}

	res, err := db.Exec(
		"INSERT INTO menu_items (category_id, name, description, price, is_available) VALUES (?, ?, ?, ?, ?)",
		req.CategoryID, req.Name, req.Description, req.Price, avail,
	)
	if err != nil {
		if mysqlErrNo(err) == 1452 {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{
				"error": "category_id does not exist",
			})
			return
		}
		log.Println(err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "could not create menu item",
		})
		return
	}

	id, _ := res.LastInsertId()
	writeJSON(w, http.StatusCreated, apiMenuItem{
		ID:          int(id),
		CategoryID:  req.CategoryID,
		Name:        req.Name,
		Description: req.Description,
		Price:       req.Price,
		IsAvailable: avail,
	})
}

// PUT /api/menus/{id} (admin/owner)
func apiUpdateMenuHandler(w http.ResponseWriter, r *http.Request, s Session) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid menu id",
		})
		return
	}

	var req struct {
		CategoryID  int    `json:"category_id"`
		Name        string `json:"name"`
		Description string `json:"description"`
		Price       int    `json:"price"`
		IsAvailable bool   `json:"is_available"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid JSON body",
		})
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	req.Description = strings.TrimSpace(req.Description)
	if req.CategoryID <= 0 || req.Name == "" || req.Price <= 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{
			"error": "category_id, name, and positive price are required",
		})
		return
	}

	res, err := db.Exec(
		"UPDATE menu_items SET category_id = ?, name = ?, description = ?, price = ?, is_available = ? WHERE id = ?",
		req.CategoryID, req.Name, req.Description, req.Price, req.IsAvailable, id,
	)
	if err != nil {
		log.Println(err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "could not update menu item",
		})
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{
			"error": "menu item not found",
		})
		return
	}

	writeJSON(w, http.StatusOK, apiMenuItem{
		ID:          id,
		CategoryID:  req.CategoryID,
		Name:        req.Name,
		Description: req.Description,
		Price:       req.Price,
		IsAvailable: req.IsAvailable,
	})
}

// DELETE /api/menus/{id} (admin/owner)
func apiDeleteMenuHandler(w http.ResponseWriter, r *http.Request, s Session) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid menu id",
		})
		return
	}

	res, err := db.Exec("DELETE FROM menu_items WHERE id = ?", id)
	if err != nil {
		if mysqlErrNo(err) == 1451 {
			writeJSON(w, http.StatusConflict, map[string]string{
				"error": "menu item is referenced by existing orders",
			})
			return
		}
		log.Println(err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "could not delete menu item",
		})
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{
			"error": "menu item not found",
		})
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// GET /api/orders (member sees own orders; admin/owner sees all)
func apiListOrdersHandler(w http.ResponseWriter, r *http.Request, s Session) {
	orders, err := fetchOrders(s.IsStaff(), s.UserID)
	if err != nil {
		log.Println(err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "server error",
		})
		return
	}
	if orders == nil {
		orders = []OrderView{}
	}
	writeJSON(w, http.StatusOK, orders)
}

// POST /api/orders (guest or member; 5% discount applied server-side for members)
func apiCreateOrderHandler(w http.ResponseWriter, r *http.Request, s Session) {
	var req apiOrderRequest
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid JSON body",
		})
		return
	}
	if len(req.Items) == 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{
			"error": "items array cannot be empty",
		})
		return
	}

	merged := map[int]int{}
	for _, it := range req.Items {
		if it.MenuItemID <= 0 || it.Qty <= 0 || it.Qty > 50 {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{
				"error": "each item needs valid menu_item_id and qty (1-50)",
			})
			return
		}
		merged[it.MenuItemID] += it.Qty
	}

	var lines []CartLine
	subtotal := 0
	for id, qty := range merged {
		var name string
		var price, avail int
		err := db.QueryRow(
			"SELECT name, price, is_available FROM menu_items WHERE id = ?", id,
		).Scan(&name, &price, &avail)
		if errors.Is(err, sql.ErrNoRows) || avail == 0 {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{
				"error": "menu item unavailable: " + strconv.Itoa(id),
			})
			return
		}
		if err != nil {
			log.Println(err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{
				"error": "server error",
			})
			return
		}

		sub := price * qty
		lines = append(lines, CartLine{
			MenuItemID: id,
			Name:       name,
			UnitPrice:  price,
			Qty:        qty,
			Subtotal:   sub,
		})
		subtotal += sub
	}

	discount := 0
	var userID any = nil
	customerName := "Guest"
	if s.IsLoggedIn() {
		discount = (subtotal * 5) / 100
		userID = s.UserID
		customerName = s.Username
	}
	finalTotal := subtotal - discount

	tx, err := db.Begin()
	if err != nil {
		log.Println(err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "server error",
		})
		return
	}
	defer tx.Rollback()

	res, err := tx.Exec(
		"INSERT INTO orders (user_id, customer_name, phone, address, status, total) VALUES (?, ?, '', '', 'pending', ?)",
		userID, customerName, finalTotal,
	)
	if err != nil {
		log.Println(err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "could not create order",
		})
		return
	}
	orderID, _ := res.LastInsertId()

	for _, line := range lines {
		_, err := tx.Exec(
			"INSERT INTO order_items (order_id, menu_item_id, qty, unit_price) VALUES (?, ?, ?, ?)",
			orderID, line.MenuItemID, line.Qty, line.UnitPrice,
		)
		if err != nil {
			log.Println(err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{
				"error": "could not save order items",
			})
			return
		}
	}

	if err := tx.Commit(); err != nil {
		log.Println(err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "server error",
		})
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"order_id":    orderID,
		"customer":    customerName,
		"subtotal":    subtotal,
		"discount":    discount,
		"final_total": finalTotal,
		"status":      "pending",
		"items":       lines,
	})
}

// PUT /api/orders/{id} (admin/owner)
func apiUpdateOrderStatusHandler(w http.ResponseWriter, r *http.Request, s Session) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid order id",
		})
		return
	}

	var req struct {
		Status string `json:"status"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid JSON body",
		})
		return
	}

	valid := map[string]bool{
		"pending":   true,
		"confirmed": true,
		"cooking":   true,
		"delivered": true,
		"cancelled": true,
	}
	if !valid[req.Status] {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{
			"error": "invalid status value",
		})
		return
	}

	res, err := db.Exec("UPDATE orders SET status = ? WHERE id = ?", req.Status, id)
	if err != nil {
		log.Println(err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error": "could not update order",
		})
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{
			"error": "order not found",
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"id":     id,
		"status": req.Status,
	})
}
