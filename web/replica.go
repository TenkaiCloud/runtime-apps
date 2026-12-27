package main

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type replica struct {
	mu                    sync.Mutex
	host, instance        string
	started               time.Time
	status, root, startup int
	checks, work          int
	history               [][2]any
}

func newReplica(host string) *replica {
	var id [16]byte
	rand.Read(id[:])
	id[6] = id[6]&15 | 64
	id[8] = id[8]&63 | 128
	return &replica{
		host: host, started: time.Now(),
		instance: fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:]),
		status:   302, root: 404, startup: 503, history: [][2]any{},
	}
}

func (p *replica) change(command string) bool {
	if command == "exit" {
		return true
	}
	field, value, _ := strings.Cut(command, " ")
	code, err := strconv.Atoi(value)
	if err != nil || (code < 200 && !(field == "status" && code == 0)) || code > 599 {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	switch field {
	case "status":
		p.status = code
	case "root":
		p.root = code
	case "startup":
		p.startup = code
	default:
		return false
	}
	p.checks = 0
	return true
}

func (p *replica) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		w.WriteHeader(405)
		return
	}
	code, body := p.response(r)
	// A timed-out probe must not hold the lock needed by work on a persistent connection.
	if code == 0 {
		time.Sleep(2 * time.Second)
		code = 200
	}
	if code == 302 {
		w.Header().Set("Location", "/ok")
	}
	w.WriteHeader(code)
	if body != "" {
		io.WriteString(w, body)
	}
}

func (p *replica) response(r *http.Request) (int, string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch r.URL.Path {
	case "/startup":
		if r.Header.Get("X-Check") == "expected" {
			code := p.startup
			// Outlast three 30-second probe periods after a restart.
			if time.Since(p.started) >= 102*time.Second {
				code = 200
			}
			p.history = append(p.history, [2]any{float64(time.Now().UnixNano()) / 1e9, code})
			return code, ""
		}
	case "/ready":
		if r.Header.Get("X-Check") == "expected" {
			p.checks++
			return p.status, ""
		}
	case "/":
		p.checks++
		return p.root, ""
	case "/ok":
		return 200, ""
	case "/counts":
		return 200, fmt.Sprintf("%d %d", p.checks, p.work)
	case "/work":
		p.work++
		return 200, p.host
	case "/state":
		_, port, _ := net.SplitHostPort(r.RemoteAddr)
		n, _ := strconv.Atoi(port)
		data, _ := json.Marshal(map[string]any{"instance": p.instance, "checks": p.history, "port": n})
		return 200, string(data)
	}
	return 403, ""
}

// The image's own HEALTHCHECK requests /. HTTP readiness must still pass when it fails.
func image(version, peer string) http.Handler {
	var checks atomic.Int64
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			fmt.Fprintf(w, "%s:%d", version, checks.Load())
			return
		}
		checks.Add(1)
		if version == "broken" {
			panic(http.ErrAbortHandler)
		}
		resp, err := client.Get("http://" + peer + ":8080/")
		if err != nil {
			panic(http.ErrAbortHandler)
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			panic(http.ErrAbortHandler)
		}
		io.WriteString(w, "ok")
	})
}
