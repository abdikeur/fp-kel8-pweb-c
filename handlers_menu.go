package main

import (
	"log"
	"net/http"
)

type MenuItem struct {
	ID          int
	Name        string
	Description string
	Price       int
}

type MenuCategory struct {
	Name  string
	Items []MenuItem
}

type HomePage struct {
	User       Session
	Categories []MenuCategory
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

	page := HomePage{User: s}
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
		// Rows arrive sorted by category, so start a new group when it changes.
		if catID != lastCat {
			page.Categories = append(page.Categories, MenuCategory{Name: catName})
			lastCat = catID
		}
		last := &page.Categories[len(page.Categories)-1]
		last.Items = append(last.Items, it)
	}
	tpl.ExecuteTemplate(w, "index.html", page)
}
