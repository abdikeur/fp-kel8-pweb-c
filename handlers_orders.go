package main

import (
	"log"
	"net/http"
	"strconv"
)

type OrderLine struct {
	ItemName  string
	Qty       int
	UnitPrice int
}

type OrderView struct {
	ID            int
	Username      string
	Status        string
	ItemsSubtotal int
	Discount      int
	Total         int
	CreatedAt     string
	Items         []OrderLine
}

type OrdersPage struct {
	User     Session
	IsManage bool
	Orders   []OrderView
	Message  string
	Success  bool
}

func fetchOrders(manage bool, userID int) ([]OrderView, error) {
	query := `
		SELECT o.id, COALESCE(u.username, 'Guest'), o.status, o.total,
		       DATE_FORMAT(o.created_at, '%Y-%m-%d %H:%i'),
		       m.name, oi.qty, oi.unit_price
		FROM orders o
		LEFT JOIN users u ON o.user_id = u.id
		JOIN order_items oi ON oi.order_id = o.id
		JOIN menu_items m ON oi.menu_item_id = m.id`
	var args []any
	if !manage {
		query += " WHERE o.user_id = ?"
		args = append(args, userID)
	}
	query += " ORDER BY o.id DESC, oi.id ASC"

	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []OrderView
	lastID := 0
	for rows.Next() {
		var o OrderView
		var line OrderLine
		if err := rows.Scan(&o.ID, &o.Username, &o.Status, &o.Total, &o.CreatedAt, &line.ItemName, &line.Qty, &line.UnitPrice); err != nil {
			return nil, err
		}
		if o.ID != lastID {
			list = append(list, o)
			lastID = o.ID
		}
		last := &list[len(list)-1]
		last.Items = append(last.Items, line)
		last.ItemsSubtotal += line.Qty * line.UnitPrice
		if last.ItemsSubtotal > last.Total {
			last.Discount = last.ItemsSubtotal - last.Total
		}
	}
	return list, nil
}

func renderOrders(w http.ResponseWriter, s Session, manage bool, msg string, success bool) {
	orders, err := fetchOrders(manage, s.UserID)
	if err != nil {
		log.Println(err)
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	tpl.ExecuteTemplate(w, "orders.html", OrdersPage{
		User:     s,
		IsManage: manage,
		Orders:   orders,
		Message:  msg,
		Success:  success,
	})
}

func myOrdersHandler(w http.ResponseWriter, r *http.Request, s Session) {
	msg, success := "", false
	if id, err := strconv.Atoi(r.URL.Query().Get("placed")); err == nil && id > 0 {
		msg = "Order #" + strconv.Itoa(id) + " placed successfully!"
		success = true
	}
	renderOrders(w, s, false, msg, success)
}

func cancelOrderHandler(w http.ResponseWriter, r *http.Request, s Session) {
	id, err := strconv.Atoi(r.FormValue("id"))
	if err != nil || id <= 0 {
		renderOrders(w, s, false, "Invalid order ID.", false)
		return
	}
	res, err := db.Exec("UPDATE orders SET status = 'cancelled' WHERE id = ? AND user_id = ? AND status = 'pending'", id, s.UserID)
	if err != nil {
		log.Println(err)
		renderOrders(w, s, false, "Could not cancel order.", false)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		renderOrders(w, s, false, "Only your own pending orders can be cancelled.", false)
		return
	}
	renderOrders(w, s, false, "Order #"+strconv.Itoa(id)+" cancelled.", true)
}

func manageOrdersHandler(w http.ResponseWriter, r *http.Request, s Session) {
	renderOrders(w, s, true, "", false)
}

func updateOrderStatusHandler(w http.ResponseWriter, r *http.Request, s Session) {
	id, err := strconv.Atoi(r.FormValue("id"))
	status := r.FormValue("status")
	valid := map[string]bool{"pending": true, "confirmed": true, "cooking": true, "delivered": true, "cancelled": true}
	if err != nil || id <= 0 || !valid[status] {
		renderOrders(w, s, true, "Invalid order ID or status.", false)
		return
	}
	res, err := db.Exec("UPDATE orders SET status = ? WHERE id = ?", status, id)
	if err != nil {
		log.Println(err)
		renderOrders(w, s, true, "Could not update order status.", false)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		renderOrders(w, s, true, "Order not found.", false)
		return
	}
	renderOrders(w, s, true, "Order #"+strconv.Itoa(id)+" updated to "+status+".", true)
}
