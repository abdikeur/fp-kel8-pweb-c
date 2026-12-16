package main

import (
	"database/sql"
	"log"
	"net/http"
	"sort"
	"strconv"
)

type CartLine struct {
	MenuItemID int
	Name       string
	UnitPrice  int
	Qty        int
	Subtotal   int
}

type CartTotals struct {
	Items          []CartLine
	Subtotal       int
	DiscountRate   int
	DiscountAmount int
	FinalTotal     int
}

type CartPage struct {
	User Session
	Cart CartTotals
}

func buildCartTotals(r *http.Request, s Session) (CartTotals, error) {
	var out CartTotals
	if s.IsLoggedIn() {
		out.DiscountRate = 5
	}

	var ids []int
	for id, qty := range s.Cart {
		if qty > 0 {
			ids = append(ids, id)
		}
	}
	sort.Ints(ids)

	for _, id := range ids {
		var name string
		var price, avail int
		err := db.QueryRow(
			"SELECT name, price, is_available FROM menu_items WHERE id = ?", id,
		).Scan(&name, &price, &avail)
		if err == sql.ErrNoRows || avail == 0 {
			mutateCart(r, func(c map[int]int) map[int]int {
				delete(c, id)
				return c
			})
			continue
		}
		if err != nil {
			return out, err
		}

		qty := s.Cart[id]
		sub := price * qty
		out.Items = append(out.Items, CartLine{
			MenuItemID: id,
			Name:       name,
			UnitPrice:  price,
			Qty:        qty,
			Subtotal:   sub,
		})
		out.Subtotal += sub
	}

	out.DiscountAmount = (out.Subtotal * out.DiscountRate) / 100
	out.FinalTotal = out.Subtotal - out.DiscountAmount
	return out, nil
}

func cartHandler(w http.ResponseWriter, r *http.Request, s Session) {
	if r.Method == http.MethodPost {
		id, _ := strconv.Atoi(r.FormValue("menu_item_id"))
		if id > 0 {
			switch r.FormValue("action") {
			case "add":
				var avail int
				err := db.QueryRow("SELECT is_available FROM menu_items WHERE id = ?", id).Scan(&avail)
				if err == nil && avail == 1 {
					mutateCart(r, func(c map[int]int) map[int]int {
						if c[id] < 50 {
							c[id]++
						}
						return c
					})
				}
				to := "/menu?added=1"
				if cat, _ := strconv.Atoi(r.FormValue("category")); cat > 0 {
					to += "&category=" + strconv.Itoa(cat)
				}
				http.Redirect(w, r, to, http.StatusSeeOther)
				return

			case "set":
				if qty, err := strconv.Atoi(r.FormValue("qty")); err == nil {
					if qty > 50 {
						qty = 50
					}
					mutateCart(r, func(c map[int]int) map[int]int {
						if qty <= 0 {
							delete(c, id)
						} else {
							c[id] = qty
						}
						return c
					})
				}

			case "remove":
				mutateCart(r, func(c map[int]int) map[int]int {
					delete(c, id)
					return c
				})
			}
		}
		http.Redirect(w, r, "/cart", http.StatusSeeOther)
		return
	}

	totals, err := buildCartTotals(r, s)
	if err != nil {
		log.Println(err)
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	s, _ = currentSession(r)
	tpl.ExecuteTemplate(w, "cart.html", CartPage{
		User: s,
		Cart: totals,
	})
}

func checkoutHandler(w http.ResponseWriter, r *http.Request, s Session) {
	totals, err := buildCartTotals(r, s)
	if err != nil {
		log.Println(err)
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	if len(totals.Items) == 0 {
		http.Redirect(w, r, "/menu", http.StatusSeeOther)
		return
	}
	if r.Method == http.MethodGet {
		s, _ = currentSession(r)
		tpl.ExecuteTemplate(w, "checkout.html", CartPage{
			User: s,
			Cart: totals,
		})
		return
	}

	var userID any = nil
	name := "Guest"
	if s.IsLoggedIn() {
		userID = s.UserID
		name = s.Username
	}

	tx, err := db.Begin()
	if err != nil {
		log.Println(err)
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	res, err := tx.Exec(
		"INSERT INTO orders (user_id, customer_name, phone, address, status, total) VALUES (?, ?, '', '', 'pending', ?)",
		userID, name, totals.FinalTotal,
	)
	if err != nil {
		log.Println(err)
		http.Error(w, "Could not create order.", http.StatusInternalServerError)
		return
	}
	orderID, _ := res.LastInsertId()

	for _, it := range totals.Items {
		_, err = tx.Exec(
			"INSERT INTO order_items (order_id, menu_item_id, qty, unit_price) VALUES (?, ?, ?, ?)",
			orderID, it.MenuItemID, it.Qty, it.UnitPrice,
		)
		if err != nil {
			log.Println(err)
			http.Error(w, "Could not save order items.", http.StatusInternalServerError)
			return
		}
	}

	if err := tx.Commit(); err != nil {
		log.Println(err)
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}

	mutateCart(r, func(map[int]int) map[int]int { return nil })

	if s.IsLoggedIn() {
		http.Redirect(w, r, "/orders?placed="+strconv.FormatInt(orderID, 10), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/menu?ordered="+strconv.FormatInt(orderID, 10), http.StatusSeeOther)
}
