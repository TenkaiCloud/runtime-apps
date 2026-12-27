package main

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestEffectSurvivesWithoutAcknowledgement(t *testing.T) {
	handler := broker()
	call := func(path string, status int) string {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/"+path, nil)
		r.RemoteAddr = "127.0.0.1:1234"
		handler.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s: got %d, want %d", path, w.Code, status)
		}
		return w.Body.String()
	}
	for _, path := range []string{"/release", "/enqueue/first-1"} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 403 {
			t.Errorf("peer %s: got %d, want 403", path, w.Code)
		}
	}
	call("relase", 404)
	call("enqueue/first-1/invalid-0", 400)
	call("enqueue/crash-7/crash-7", 409)
	call("enqueue/crash-7/next-2-11", 200)
	call("claim/", 400)
	if job := call("claim/A", 200); job != "crash-7" {
		t.Fatal(job)
	}
	call("effect/B/crash-7", 409)
	call("effect/A/crash-7", 200)
	call("enqueue/crash-7", 409)
	call("ack/B/crash-7", 409)
	if job := call("claim/B", 200); job != "next-2-11" {
		t.Fatal(job)
	}
	call("effect/B/next-2-11", 200)
	var got state
	if err := json.Unmarshal([]byte(call("ack/B/next-2-11", 200)), &got); err != nil {
		t.Fatal(err)
	}
	if got.Balance != 18 || len(got.Pending) != 1 || got.Pending["crash-7"] != "A" || got.Waiting == nil || len(got.Waiting) != 0 {
		t.Fatalf("unexpected state: %+v", got)
	}
}
