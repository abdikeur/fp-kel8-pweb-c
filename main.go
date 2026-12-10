package main

import (
	"html/template"
	"log"
	"net/http"
)

var tpl = template.Must(template.ParseGlob("templates/*.html"))

func main() {
	connectDB()
	defer db.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", homeHandler)

	log.Println("Server running at http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}
