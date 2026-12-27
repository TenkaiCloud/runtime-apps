package main

import (
	"errors"
	"io"
	"net/http/httptest"
	"os"
	"testing"
)

func TestReadinessDoesNotStopWork(t *testing.T) {
	t.Chdir(t.TempDir())
	var state gatewayState
	server := httptest.NewServer(state.handler("replica-a"))
	defer server.Close()
	check := func(path string, status int) {
		t.Helper()
		res, err := server.Client().Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != status || string(body) != "replica-a" {
			t.Fatalf("%s: got %d %q, want %d replica-a", path, res.StatusCode, body, status)
		}
	}
	control := func(cmd string) {
		t.Helper()
		if !state.change(cmd) {
			t.Fatal("rejected command", cmd)
		}
	}
	check("/ready", 503)
	control("ready")
	check("/ready", 200)
	control("fail")
	check("/ready", 503)
	if _, err := os.Stat("work"); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unexpected work marker before request", err)
	}
	check("/work", 200)
	if _, err := os.Stat("work"); err != nil {
		t.Fatal(err)
	}
	control("ready")
	check("/ready", 200)
}
