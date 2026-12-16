package main

import (
	"log"
	"net/http"
	"strconv"
	"strings"
)

type MenuItem struct {
	ID          int
	Name        string
	Description string
	Price       int
}

type MenuCategory struct {
	ID    int
	Name  string
	Items []MenuItem
}

type HomePage struct {
	User       Session
	Weather    WeatherInfo
	Categories []MenuCategory
}

type CategoryOption struct {
	ID   int
	Name string
}

type PublicMenuPage struct {
	User           Session
	Categories     []CategoryOption
	ActiveCategory int
	Groups         []MenuCategory
	Notice         string
}

type MenuManageRow struct {
	ID           int
	CategoryID   int
	CategoryName string
	Name         string
	Description  string
	Price        int
	IsAvailable  bool
}

type MenuDashboardPage struct {
	User       Session
	Categories []CategoryOption
	Items      []MenuManageRow
	Message    string
	Success    bool
}

func homeHandler(w http.ResponseWriter, r *http.Request, s Session) {
	rows, err := db.Query(`
		SELECT c.id, c.name, m.id, m.name, m.description, m.price
		FROM menu_items m
		JOIN categories c ON m.category_id = c.id
		WHERE m.is_available = 1
		ORDER BY c.id, m.name`)
	if err != nil {
		log.Println(err)
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	page := HomePage{
		User:    s,
		Weather: getSurabayaWeather(),
	}
	lastCat := 0
	for rows.Next() {
		var catID int
		var catName string
		var it MenuItem
		if err := rows.Scan(&catID, &catName, &it.ID, &it.Name, &it.Description, &it.Price); err != nil {
			log.Println(err)
			http.Error(w, "Server error", http.StatusInternalServerError)
			return
		}
		if catID != lastCat {
			page.Categories = append(page.Categories, MenuCategory{ID: catID, Name: catName})
			lastCat = catID
		}
		last := &page.Categories[len(page.Categories)-1]
		if len(last.Items) < 3 {
			last.Items = append(last.Items, it)
		}
	}
	tpl.ExecuteTemplate(w, "index.html", page)
}

func publicMenuHandler(w http.ResponseWriter, r *http.Request, s Session) {
	catRows, err := db.Query("SELECT id, name FROM categories ORDER BY id ASC")
	if err != nil {
		log.Println(err)
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	defer catRows.Close()

	activeCat, _ := strconv.Atoi(r.URL.Query().Get("category"))
	page := PublicMenuPage{User: s, ActiveCategory: activeCat}

	if r.URL.Query().Get("added") == "1" {
		page.Notice = "Item added to your cart."
	} else if id, err := strconv.Atoi(r.URL.Query().Get("ordered")); err == nil && id > 0 {
		page.Notice = "Order #" + strconv.Itoa(id) + " placed!"
	}

	for catRows.Next() {
		var c CategoryOption
		if err := catRows.Scan(&c.ID, &c.Name); err != nil {
			log.Println(err)
			http.Error(w, "Server error", http.StatusInternalServerError)
			return
		}
		page.Categories = append(page.Categories, c)
	}

	query := `
		SELECT c.id, c.name, m.id, m.name, m.description, m.price
		FROM menu_items m
		JOIN categories c ON m.category_id = c.id
		WHERE m.is_available = 1`
	var args []any
	if activeCat > 0 {
		query += " AND c.id = ?"
		args = append(args, activeCat)
	}
	query += " ORDER BY c.id, m.name"

	rows, err := db.Query(query, args...)
	if err != nil {
		log.Println(err)
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	lastCat := 0
	for rows.Next() {
		var catID int
		var catName string
		var it MenuItem
		if err := rows.Scan(&catID, &catName, &it.ID, &it.Name, &it.Description, &it.Price); err != nil {
			log.Println(err)
			http.Error(w, "Server error", http.StatusInternalServerError)
			return
		}
		if catID != lastCat {
			page.Groups = append(page.Groups, MenuCategory{ID: catID, Name: catName})
			lastCat = catID
		}
		last := &page.Groups[len(page.Groups)-1]
		last.Items = append(last.Items, it)
	}

	tpl.ExecuteTemplate(w, "menu.html", page)
}

func renderMenuDashboard(w http.ResponseWriter, s Session, msg string, success bool) {
	catRows, err := db.Query("SELECT id, name FROM categories ORDER BY id ASC")
	if err != nil {
		log.Println(err)
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	defer catRows.Close()

	page := MenuDashboardPage{User: s, Message: msg, Success: success}
	for catRows.Next() {
		var c CategoryOption
		if err := catRows.Scan(&c.ID, &c.Name); err != nil {
			log.Println(err)
			http.Error(w, "Server error", http.StatusInternalServerError)
			return
		}
		page.Categories = append(page.Categories, c)
	}

	itemRows, err := db.Query(`
		SELECT m.id, m.category_id, c.name, m.name, m.description, m.price, m.is_available
		FROM menu_items m
		JOIN categories c ON m.category_id = c.id
		ORDER BY c.id ASC, m.id ASC`)
	if err != nil {
		log.Println(err)
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	defer itemRows.Close()

	for itemRows.Next() {
		var it MenuManageRow
		if err := itemRows.Scan(&it.ID, &it.CategoryID, &it.CategoryName, &it.Name, &it.Description, &it.Price, &it.IsAvailable); err != nil {
			log.Println(err)
			http.Error(w, "Server error", http.StatusInternalServerError)
			return
		}
		page.Items = append(page.Items, it)
	}

	tpl.ExecuteTemplate(w, "dashboard_menu.html", page)
}

func menuDashboardHandler(w http.ResponseWriter, r *http.Request, s Session) {
	renderMenuDashboard(w, s, "", false)
}

func createMenuHandler(w http.ResponseWriter, r *http.Request, s Session) {
	categoryID, _ := strconv.Atoi(r.FormValue("category_id"))
	name := strings.TrimSpace(r.FormValue("name"))
	description := strings.TrimSpace(r.FormValue("description"))
	price, err := strconv.Atoi(r.FormValue("price"))
	isAvailable := 0
	if r.FormValue("is_available") == "1" {
		isAvailable = 1
	}

	if categoryID <= 0 || name == "" || err != nil || price <= 0 {
		renderMenuDashboard(w, s, "All fields must be valid and price > 0.", false)
		return
	}

	_, err = db.Exec(
		"INSERT INTO menu_items (category_id, name, description, price, is_available) VALUES (?, ?, ?, ?, ?)",
		categoryID, name, description, price, isAvailable,
	)
	if err != nil {
		log.Println(err)
		renderMenuDashboard(w, s, "Could not add menu item.", false)
		return
	}
	renderMenuDashboard(w, s, "Menu item '"+name+"' added.", true)
}

func updateMenuHandler(w http.ResponseWriter, r *http.Request, s Session) {
	id, errID := strconv.Atoi(r.FormValue("id"))
	categoryID, _ := strconv.Atoi(r.FormValue("category_id"))
	name := strings.TrimSpace(r.FormValue("name"))
	description := strings.TrimSpace(r.FormValue("description"))
	price, errPrice := strconv.Atoi(r.FormValue("price"))
	isAvailable := 0
	if r.FormValue("is_available") == "1" {
		isAvailable = 1
	}

	if errID != nil || id <= 0 || categoryID <= 0 || name == "" || errPrice != nil || price <= 0 {
		renderMenuDashboard(w, s, "All fields must be valid and price > 0.", false)
		return
	}

	res, err := db.Exec(
		"UPDATE menu_items SET category_id = ?, name = ?, description = ?, price = ?, is_available = ? WHERE id = ?",
		categoryID, name, description, price, isAvailable, id,
	)
	if err != nil {
		log.Println(err)
		renderMenuDashboard(w, s, "Could not update menu item.", false)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		renderMenuDashboard(w, s, "Menu item not found.", false)
		return
	}
	renderMenuDashboard(w, s, "Menu item '"+name+"' updated.", true)
}

func deleteMenuHandler(w http.ResponseWriter, r *http.Request, s Session) {
	id, err := strconv.Atoi(r.FormValue("id"))
	if err != nil || id <= 0 {
		renderMenuDashboard(w, s, "Invalid menu ID.", false)
		return
	}

	res, err := db.Exec("DELETE FROM menu_items WHERE id = ?", id)
	switch {
	case err == nil:
		if n, _ := res.RowsAffected(); n == 0 {
			renderMenuDashboard(w, s, "Menu item not found.", false)
			return
		}
		renderMenuDashboard(w, s, "Menu item deleted.", true)
	case mysqlErrNo(err) == 1451:
		renderMenuDashboard(w, s, "Cannot delete: item is in existing orders. Uncheck 'Active' instead.", false)
	default:
		log.Println(err)
		renderMenuDashboard(w, s, "Could not delete menu item.", false)
	}
}
