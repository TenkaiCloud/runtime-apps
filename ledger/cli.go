package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"syscall"
	"time"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(args []string) error {
	if len(args) == 1 && args[0] == "orders" {
		return orders()
	}
	if len(args) > 0 && args[0] == "receipt" {
		return receipt(args[1:])
	}
	if len(args) == 1 {
		switch args[0] {
		case "commands", "jobs":
			return http.ListenAndServe(":8080", register(args[0] == "jobs"))
		case "state", "events", "release":
			return request("GET", "127.0.0.1", args[0], 3*time.Second)
		case "shop", "notes", "preview":
			mux := http.NewServeMux()
			mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
			if args[0] == "preview" {
				mux.HandleFunc("GET /version", func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, "/version") })
			}
			if args[0] == "notes" {
				// A restart must expose the restored file, not generate a new identity.
				if _, err := os.Stat("/tmp/note"); errors.Is(err, os.ErrNotExist) {
					id := make([]byte, 16)
					rand.Read(id)
					id[6] = id[6]&15 | 64
					id[8] = id[8]&63 | 128
					if err := os.WriteFile("/tmp/note", fmt.Appendf(nil, "%x", id), 0644); err != nil {
						return err
					}
				} else if err != nil {
					return err
				}
				mux.HandleFunc("GET /note", func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, "/tmp/note") })
			}
			return http.ListenAndServe(":8080", mux)
		case "overwrite":
			before, err := os.ReadFile("/tmp/note")
			if err != nil {
				return err
			}
			fmt.Println(string(before))
			for {
				if err := os.WriteFile("/tmp/note", []byte("half\n"), 0644); err != nil {
					return err
				}
				time.Sleep(time.Second)
			}
		case "fail":
			os.Exit(23)
		case "report":
			stamp := os.Getenv("STAMP")
			fmt.Println(stamp)
			if stamp != "A" {
				os.Exit(23)
			}
			time.Sleep(120 * time.Second)
			return nil
		}
	}
	if len(args) == 2 {
		switch args[0] {
		case "up", "down":
			stamp, ok := os.LookupEnv("STAMP")
			if !ok {
				return errors.New("missing STAMP")
			}
			return request("POST", args[1], args[0]+"/"+stamp, 930*time.Second)
		case "write":
			name, err := os.Hostname()
			if err != nil {
				return err
			}
			return request("POST", args[1], name, 930*time.Second)
		case "note":
			return request("GET", args[1], "note", 5*time.Second)
		case "recover":
			return recoverNote(args[1])
		}
	}
	return errors.New("usage: ledger commands|jobs|state|events|release|shop|notes|overwrite|fail|report|preview|orders, ledger receipt MODE or ledger up|down|write|note|recover SERVICE")
}

func request(method, host, path string, timeout time.Duration) error {
	req, err := http.NewRequest(method, "http://"+host+":8080/"+path, nil)
	if err != nil {
		return err
	}
	client := http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return errors.New(res.Status)
	}
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if path == "note" {
		fmt.Println(string(body))
	} else if method == "GET" {
		_, err = os.Stdout.Write(body)
	}
	return err
}

func recoverNote(host string) error {
	// Routing can lag readiness. Retry only the connection, never a GET that reached the writer.
	transport := &http.Transport{DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		dialer := net.Dialer{Timeout: 5 * time.Second}
		for {
			conn, err := dialer.DialContext(ctx, network, addr)
			if !errors.Is(err, syscall.EHOSTUNREACH) {
				if err == nil {
					err = conn.SetDeadline(time.Now().Add(5 * time.Second))
				}
				return conn, err
			}
			time.Sleep(time.Second)
		}
	}}
	client := http.Client{Timeout: time.Minute, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Get("http://" + host + ":8080/note")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"status": res.StatusCode, "body": string(body)})
}
