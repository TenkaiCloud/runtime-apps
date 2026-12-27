package main

import (
	"database/sql"
	"net/url"
	"os"
)

// Each order needs a separate commit so a restore can stop between consecutive orders.
func orders() error {
	binding := url.URL{Scheme: "postgres", Host: os.Getenv("DB_HOST"), Path: "/app",
		User: url.UserPassword("tenkai", os.Getenv("DB_PASSWORD")), RawQuery: "sslmode=require"}
	db, err := sql.Open("postgres", binding.String())
	if err != nil {
		return err
	}
	defer db.Close()
	insert, err := db.Prepare("INSERT INTO orders VALUES ($1)")
	if err != nil {
		return err
	}
	defer insert.Close()
	for id := 1; id <= 20000; id++ {
		if _, err := insert.Exec(id); err != nil {
			return err
		}
	}
	return nil
}
