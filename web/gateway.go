package main

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"
)

func runGateway(args []string) error {
	if len(args) == 0 {
		// The harness observes /tmp/work and /tmp/held even when exec starts elsewhere.
		if err := os.Chdir("/tmp"); err != nil {
			return err
		}
		host, err := os.Hostname()
		if err != nil {
			return err
		}
		port := os.Getenv("PORT")
		if port == "" {
			port = "8080"
		}
		var state gatewayState
		controls(state.change)
		return http.ListenAndServe(":"+port, state.handler(host))
	}
	if len(args) == 3 && args[0] == "probe" {
		return probeGateway(args[1:])
	}
	return errors.New("usage: web gateway [probe LOCAL PEER]")
}

type gatewayState struct {
	ready, slow atomic.Bool
}

func (s *gatewayState) change(command string) bool {
	switch command {
	case "ready", "fail":
		s.ready.Store(command == "ready")
	case "slow", "fast":
		s.slow.Store(command == "slow")
	default:
		return false
	}
	return true
}

func (s *gatewayState) handler(host string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ready":
			if !s.ready.Load() {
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
			if s.slow.Load() {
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

func probeGateway(hosts []string) error {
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
