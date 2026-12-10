package main

import (
	"database/sql"
	"log"

	_ "github.com/go-sql-driver/mysql"
)

var db *sql.DB

func connectDB() {
	dsn := "root:@tcp(127.0.0.1:3306)/db_nasiuduk?charset=utf8mb4"
	var err error
	db, err = sql.Open("mysql", dsn)
	if err != nil {
		log.Fatal("Connection failed: ", err)
	}
	if err = db.Ping(); err != nil {
		log.Fatal("Connection failed: ", err)
	}
}
