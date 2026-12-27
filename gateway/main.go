package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"syscall"
	"time"
)

func main() {
	// The harness observes /tmp/work and /tmp/held even when exec starts elsewhere.
	if err := os.Chdir("/tmp"); err != nil {
		log.Fatal(err)
	}
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		host, err := os.Hostname()
		if err != nil {
			return err
		}
		port := os.Getenv("PORT")
		if port == "" {
			port = "8080"
		}
		return http.ListenAndServe(":"+port, gateway(host))
	}
	if len(args) == 3 && args[0] == "probe" {
		return probe(args[1:])
	}
	if len(args) == 1 {
		switch args[0] {
		case "ready":
			return os.WriteFile("ready", nil, 0600)
		case "fail":
			return clearMarker("ready")
		case "slow":
			return os.WriteFile("slow-root", nil, 0600)
		case "fast":
			return clearMarker("slow-root")
		}
	}
	return errors.New("usage: gateway [ready|fail|slow|fast|probe LOCAL PEER]")
}

func clearMarker(name string) error {
	err := os.Remove(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func gateway(host string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ready":
			if _, err := os.Stat("ready"); err != nil {
				w.WriteHeader(http.StatusServiceUnavailable)
			}
		case "/work", "/held":
			if err := os.WriteFile(r.URL.Path[1:], nil, 0600); err != nil {
				http.Error(w, "cannot record request", 500)
				return
			}
			if r.URL.Path == "/held" {
				time.Sleep(12 * time.Second)
			}
		case "/":
			if _, err := os.Stat("slow-root"); err == nil {
				time.Sleep(120 * time.Second)
			}
		case "/stream":
			const ticks, suffix = 13, "end"
			w.Header().Set("Content-Length", strconv.Itoa(ticks+len(suffix)))
			// Keep the stream active across a one-minute gateway timeout.
			for range ticks {
				if _, err := io.WriteString(w, "."); err != nil {
					return
				}
				if err := http.NewResponseController(w).Flush(); err != nil {
					return
				}
				time.Sleep(5 * time.Second)
			}
			io.WriteString(w, suffix)
			return
		}
		io.WriteString(w, host)
	})
}

func probe(hosts []string) error {
	// Resolve both names first. DNS failure is not evidence of TCP isolation.
	var addresses [2]string
	for i, host := range hosts {
		ip, err := net.ResolveIPAddr("ip4", host)
		if err != nil {
			return err
		}
		addresses[i] = net.JoinHostPort(ip.String(), "8080")
	}
	var results [2]string
	for i, address := range addresses {
		conn, err := net.DialTimeout("tcp4", address, 2*time.Second)
		switch {
		case err == nil:
			conn.Close()
			results[i] = "connected"
		case errors.Is(err, syscall.ECONNREFUSED):
			results[i] = "refused"
		case os.IsTimeout(err):
			results[i] = "timeout"
		default:
			return err
		}
	}
	fmt.Println(results[0], results[1])
	return nil
}
