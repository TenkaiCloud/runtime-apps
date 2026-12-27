package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"
)

func register(jobs bool) http.Handler {
	var mu sync.Mutex
	gate := make(chan struct{})
	open := sync.OnceFunc(func() { close(gate) })
	state := struct {
		Attempts []string `json:"attempts"`
		Effects  []string `json:"effects"`
	}{[]string{}, []string{}}
	events := [][3]any{}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.RequestURI
		switch r.Method {
		case http.MethodPost:
			mu.Lock()
			if jobs {
				events = append(events, [3]any{"write", path, float64(time.Now().UnixNano()) / 1e9})
			} else {
				state.Attempts = append(state.Attempts, path)
			}
			mu.Unlock()
			// A lost reply must not cancel the effect. Only release or the server deadline ends the wait.
			select {
			case <-gate:
			case <-time.After(900 * time.Second):
				w.WriteHeader(504)
				return
			}
			mu.Lock()
			if jobs {
				events = append(events, [3]any{"finish", path, float64(time.Now().UnixNano()) / 1e9})
			} else {
				state.Effects = append(state.Effects, path)
			}
			mu.Unlock()
		case http.MethodGet:
			if path == "/release" {
				// A network request must never unblock a held operation.
				if !strings.HasPrefix(r.RemoteAddr, "127.0.0.1:") {
					w.WriteHeader(http.StatusForbidden)
					return
				}
				open()
			}
		default:
			w.WriteHeader(405)
			return
		}
		mu.Lock()
		var snapshot any = state
		if jobs {
			snapshot = events
		}
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(snapshot)
	})
}
