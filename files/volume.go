package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	"unicode/utf8"
)

func volumeWriter(mode string) {
	switch mode {
	case "normal", "large", "blocked", "crash":
	default:
		log.Fatal("usage: files volume normal|large|blocked|crash")
	}
	enterVolume()
	// Witness overlap without serializing writers. Keep the descriptor live until exit.
	lock, err := os.OpenFile("writer", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		log.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			log.Fatal(err)
		}
		if err := os.WriteFile("overlap", nil, 0644); err != nil {
			log.Fatal(err)
		}
	}
	db := openWiki()
	if _, err := db.Exec("CREATE TABLE IF NOT EXISTS starts(id TEXT PRIMARY KEY)"); err != nil {
		log.Fatal(err)
	}
	var id [16]byte
	rand.Read(id[:])
	token := hex.EncodeToString(id[:])
	f, err := os.OpenFile(token, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		log.Fatal(err)
	}
	if _, err := f.Write(bytes.Repeat([]byte(token), 4096)); err != nil {
		log.Fatal(err)
	}
	if err := f.Sync(); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO starts VALUES (?)", token); err != nil {
		log.Fatal(err)
	}
	if mode == "crash" {
		// Leave the committed WAL for the next writer, without a checkpoint or readiness.
		os.Exit(17)
	}
	if mode == "large" || mode == "blocked" {
		// The disk pressure scenario leaves less than 6 MiB for a copy.
		if _, err := os.Stat("large"); errors.Is(err, os.ErrNotExist) {
			data := make([]byte, 6*1024*1024)
			rand.Read(data)
			if err := os.WriteFile("large", data, 0644); err != nil {
				log.Fatal(err)
			}
		} else if err != nil {
			log.Fatal(err)
		}
	}
	term := make(chan os.Signal, 1)
	signal.Notify(term, syscall.SIGTERM)
	go func() {
		<-term
		// DELETE can return while the old writer still owns its files.
		time.Sleep(4 * time.Second)
		os.Exit(0)
	}()
	if mode == "blocked" {
		time.Sleep(900 * time.Second)
	}
	http.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		rows, err := db.Query("SELECT id FROM starts ORDER BY rowid")
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		defer rows.Close()
		var ids []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			ids = append(ids, id)
		}
		if err := rows.Err(); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		json.NewEncoder(w).Encode(ids)
	})
	log.Fatal(http.ListenAndServe(":"+os.Getenv("PORT"), nil))
}

func firstRead(host string) {
	type attempt struct {
		MS     int64  `json:"ms"`
		Error  string `json:"error,omitempty"`
		Status int    `json:"status,omitempty"`
	}
	var sample struct {
		Attempts []attempt `json:"attempts"`
		Body     *string   `json:"body,omitempty"`
	}
	start := time.Now()
	defer func() { json.NewEncoder(os.Stdout).Encode(sample) }()
	failure := func(err error) {
		sample.Attempts = append(sample.Attempts, attempt{MS: time.Since(start).Milliseconds(), Error: err.Error()})
	}
	// A Ready Pod can still be unreachable. Retry only the connection, never the first GET.
	deadline := start.Add(60 * time.Second)
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	dialer := net.Dialer{Timeout: 5 * time.Second}
	var conn net.Conn
	for {
		c, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(host, "8080"))
		if err == nil {
			conn = c
			break
		}
		failure(err)
		if !errors.Is(err, syscall.EHOSTUNREACH) {
			return
		}
		select {
		case <-ctx.Done():
			failure(ctx.Err())
			return
		case <-time.After(time.Second):
		}
	}
	defer conn.Close()
	if limit := time.Now().Add(5 * time.Second); limit.Before(deadline) {
		deadline = limit
	}
	if err := conn.SetDeadline(deadline); err != nil {
		failure(err)
		return
	}
	req, err := http.NewRequest("GET", "http://"+net.JoinHostPort(host, "8080")+"/", nil)
	if err != nil {
		failure(err)
		return
	}
	if err := req.Write(conn); err != nil {
		failure(err)
		return
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), req)
	if err != nil {
		failure(err)
		return
	}
	body := ""
	if resp.StatusCode == http.StatusOK {
		data, err := io.ReadAll(resp.Body)
		if err != nil {
			failure(err)
			return
		}
		if !utf8.Valid(data) {
			failure(errors.New("invalid UTF-8 response"))
			return
		}
		body = string(data)
	}
	sample.Body = &body
	sample.Attempts = append(sample.Attempts, attempt{MS: time.Since(start).Milliseconds(), Status: resp.StatusCode})
}
