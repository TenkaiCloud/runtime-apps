package main

import (
	"context"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"
)

func TestLostReplyAndRepeatedPost(t *testing.T) {
	for _, tc := range []struct{ mode, held, done string }{
		{"commands", `{"attempts":["/up/x"],"effects":[]}`, `{"attempts":["/up/x","/up/x"],"effects":["/up/x","/up/x"]}`},
		{"jobs", `[["write","/up/x",946684800]]`, `[["write","/up/x",946684800],["finish","/up/x",946684801],["write","/up/x",946684801],["finish","/up/x",946684801]]`},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := register(tc.mode == "jobs")
				get := func(path string) string {
					w := httptest.NewRecorder()
					r := httptest.NewRequest("GET", path, nil)
					r.RemoteAddr = "127.0.0.1:1234"
					h.ServeHTTP(w, r)
					return w.Body.String()
				}
				ctx, cancel := context.WithCancel(t.Context())
				go h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, "POST", "/up/x", nil))
				synctest.Wait()
				cancel()
				peer := httptest.NewRecorder()
				h.ServeHTTP(peer, httptest.NewRequest("GET", "/release", nil))
				if peer.Code != 403 {
					t.Errorf("peer release: got %d, want 403", peer.Code)
				}
				time.Sleep(time.Second)
				if got := get("/"); got != tc.held+"\n" {
					t.Errorf("held: %s", got)
				}
				get("/release")
				synctest.Wait()
				h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/up/x", nil))
				if got := get("/"); got != tc.done+"\n" {
					t.Errorf("done: %s", got)
				}
			})
		})
	}
}

func TestDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := register(false)
		start := time.Now()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "/down/x", nil))
		if w.Code != 504 || time.Since(start) != 900*time.Second {
			t.Fatalf("got %d after %s", w.Code, time.Since(start))
		}
	})
}
