package main

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"
)

func TestStartupAfterRestart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		first := newReplica("web")
		first.change("startup 200")
		web := newReplica("web")
		probe := httptest.NewRequest("GET", "/startup", nil)
		probe.Header.Set("X-Check", "expected")
		if code, _ := first.response(probe); code != 200 {
			t.Fatal(code)
		}
		time.Sleep(101 * time.Second)
		web.response(probe)
		time.Sleep(time.Second)
		web.response(probe)
		r := httptest.NewRequest("GET", "/state", nil)
		r.RemoteAddr = "127.0.0.1:49512"
		w := httptest.NewRecorder()
		web.ServeHTTP(w, r)
		var state struct {
			Instance string
			Checks   [][2]float64
			Port     int
		}
		if err := json.Unmarshal(w.Body.Bytes(), &state); err != nil {
			t.Fatal(err)
		}
		if state.Instance == "" || state.Instance == first.instance || state.Port != 49512 || len(state.Checks) != 2 || state.Checks[0][1] != 503 || state.Checks[1][1] != 200 || state.Checks[1][0]-state.Checks[0][0] != 1 {
			t.Fatal(state)
		}
	})
}

func TestWorkDuringSlowCheck(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		web := newReplica("web")
		get := func(path string) *httptest.ResponseRecorder {
			r := httptest.NewRequest("GET", path, nil)
			r.Header.Set("X-Check", "expected")
			w := httptest.NewRecorder()
			web.ServeHTTP(w, r)
			return w
		}
		get("/")
		get("/work")
		web.change("status 0")
		done := make(chan int, 1)
		go func() { done <- get("/ready").Code }()
		synctest.Wait()
		start := time.Now()
		if get("/work").Body.String() != "web" || get("/counts").Body.String() != "1 2" || time.Since(start) != 0 {
			t.Error("work blocked or counters lost")
		}
		if <-done != 200 || time.Since(start) != 2*time.Second {
			t.Fatal("expected a slow success")
		}
	})
}
