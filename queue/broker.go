package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type event struct {
	Action string  `json:"action"`
	Owner  string  `json:"owner"`
	Job    string  `json:"job"`
	At     float64 `json:"at"`
}

type state struct {
	Waiting  []string          `json:"waiting"`
	Pending  map[string]string `json:"pending"`
	Events   []event           `json:"events"`
	Balance  int               `json:"balance"`
	Released bool              `json:"released"`
}

func amount(job string) int {
	i := strings.LastIndexByte(job, '-')
	if i < 1 {
		return 0
	}
	value, err := strconv.Atoi(job[i+1:])
	if err != nil {
		return 0
	}
	return value
}

func broker() http.Handler {
	var mu sync.Mutex
	s := state{Waiting: []string{}, Pending: map[string]string{}, Events: []event{}}
	admitted := map[string]bool{}
	seen := map[string]bool{}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		action, args, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		// Only the local CLI drives the scenario. Consumers use the network for delivery.
		if (action == "release" || action == "enqueue") && !strings.HasPrefix(r.RemoteAddr, "127.0.0.1:") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		owner, job, _ := strings.Cut(args, "/")
		// Keep each operation and its snapshot in the same order across replicas.
		mu.Lock()
		defer mu.Unlock()
		record := func() {
			s.Events = append(s.Events, event{action, owner, job, float64(time.Now().UnixMilli()) / 1000})
		}
		switch action {
		case "admit":
			fmt.Fprint(w, !admitted[owner])
			admitted[owner] = true
			return
		case "release":
			s.Released = true
		case "released":
			fmt.Fprint(w, s.Released)
			return
		case "enqueue":
			jobs := strings.Split(args, "/")
			// A second delivery under the same name would overwrite the first owner.
			batch := maps.Clone(seen)
			for _, name := range jobs {
				if amount(name) <= 0 {
					http.Error(w, "expected job-amount", http.StatusBadRequest)
					return
				}
				if batch[name] {
					w.WriteHeader(http.StatusConflict)
					return
				}
				batch[name] = true
			}
			seen = batch
			s.Waiting = append(s.Waiting, jobs...)
		case "claim":
			if owner == "" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if len(s.Waiting) > 0 {
				job, s.Waiting = s.Waiting[0], s.Waiting[1:]
				s.Pending[job] = owner
				record()
				fmt.Fprint(w, job)
			}
			return
		case "effect", "ack":
			if current, ok := s.Pending[job]; !ok || current != owner {
				w.WriteHeader(http.StatusConflict)
				return
			}
			if action == "effect" {
				// A crash after this write must leave the delivery pending.
				s.Balance += amount(job)
			} else {
				delete(s.Pending, job)
			}
			record()
		case "start", "stop":
			record()
		case "state":
		default:
			http.NotFound(w, r)
			return
		}
		json.NewEncoder(w).Encode(s)
	})
}
