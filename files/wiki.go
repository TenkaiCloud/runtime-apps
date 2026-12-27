package main

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"

	_ "modernc.org/sqlite"
)

func enterVolume() {
	if err := syscall.Setgroups(nil); err != nil {
		log.Fatal(err)
	}
	if err := syscall.Setgid(65534); err != nil {
		log.Fatal(err)
	}
	if err := syscall.Setuid(65534); err != nil {
		log.Fatal(err)
	}
	if err := os.Chdir("/tmp"); err != nil {
		log.Fatal(err)
	}
}

// Keep one connection open until the process exits. Closing the last connection
// would checkpoint the WAL and let a backup omit it without losing a row.
func openWiki() *sql.DB {
	db, err := sql.Open("sqlite", "file:wiki.db?_pragma=busy_timeout(5000)&_pragma=synchronous(FULL)&_pragma=wal_autocheckpoint(0)")
	if err != nil {
		log.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	var mode string
	if err := db.QueryRow("PRAGMA journal_mode=WAL").Scan(&mode); err != nil || mode != "wal" {
		log.Fatalf("journal mode %q: %v", mode, err)
	}
	return db
}

func serveWiki(mode string) {
	if mode != "replace" && mode != "append" {
		log.Fatal("expected replace or append")
	}
	host := os.Getenv("DB_HOST")
	if mode == "append" && host == "" {
		log.Fatal("missing DB_HOST")
	}
	enterVolume()
	_, statErr := os.Stat("wiki.db")
	db := openWiki()
	// Only initialize an empty volume. A restart must not repair a partial restore.
	if os.IsNotExist(statErr) {
		if _, err := db.Exec("CREATE TABLE wiki(note TEXT); PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
			log.Fatal(err)
		}
	}
	term := make(chan os.Signal, 1)
	signal.Notify(term, syscall.SIGTERM)
	go func() {
		<-term
		os.Exit(0)
	}()
	var mu sync.Mutex
	http.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		// A probe must see the file and its row from the same request.
		mu.Lock()
		defer mu.Unlock()
		body, err := wikiPage(db, mode, host, r.URL.Path)
		if err != nil {
			log.Print(err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		fmt.Fprint(w, body)
	})
	log.Fatal(http.ListenAndServe(":8080", nil))
}

func wikiPage(db *sql.DB, mode, host, path string) (string, error) {
	if path == "/before" || path == "/after" || (mode == "replace" && path == "/since") {
		note := path[1:]
		if mode == "replace" {
			var old string
			err := db.QueryRow("SELECT note FROM wiki").Scan(&old)
			if err == nil {
				if err := os.Remove(old); err != nil {
					return "", err
				}
			} else if err != sql.ErrNoRows {
				return "", err
			}
		}
		if err := os.WriteFile(note, []byte(note), 0644); err != nil {
			return "", err
		}
		statement := "INSERT INTO wiki VALUES (?)"
		if mode == "replace" {
			statement = "INSERT OR REPLACE INTO wiki(rowid,note) VALUES (1,?)"
		}
		if _, err := db.Exec(statement, note); err != nil {
			return "", err
		}
	}
	rows, err := db.Query("SELECT note FROM wiki ORDER BY rowid")
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var notes, files []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return "", err
		}
		data, err := os.ReadFile(name)
		if err != nil {
			return "", err
		}
		notes = append(notes, string(data))
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if mode == "replace" {
		if len(notes) == 0 {
			return "empty", nil
		}
		return strings.Join(notes, ","), nil
	}
	for _, name := range []string{"before", "after"} {
		if _, err := os.Stat(name); err == nil {
			files = append(files, name)
		} else if !os.IsNotExist(err) {
			return "", err
		}
	}
	return strings.Join(notes, ",") + ":" + strings.Join(files, ",") + ":" + host, nil
}
