package main

import (
	"crypto/sha256"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestEndpointRecordsAllFourInflightS3ResponsesAtStop(t *testing.T) {
	t.Setenv("NO_PROXY", "example.com")
	t.Setenv("no_proxy", "example.com")
	prefix := t.TempDir() + "/probe"
	stop := prefix + ".stop"
	var arrivals, gets atomic.Int32
	release := make(chan struct{})
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || r.Header.Get("x-amz-content-sha256") != fmt.Sprintf("%x", sha256.Sum256(body)) || !strings.Contains(r.Header.Get("Authorization"), "/region/s3/aws4_request") {
			t.Error("expected a signed request with the payload digest")
		}
		if arrivals.Add(1) == 4 {
			if err := os.WriteFile(stop, nil, 0600); err != nil {
				t.Error(err)
			}
			close(release)
		}
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /bucket/seed-read.txt":
			if gets.Add(1) == 1 {
				fmt.Fprint(w, "seed")
			} else {
				fmt.Fprint(w, "wrong")
			}
		case "PUT /bucket/probe-1-1.txt":
			w.WriteHeader(http.StatusServiceUnavailable)
		case "PUT /bucket/probe-2-1.txt":
			if string(body) != "probe-2-1" {
				t.Errorf("unexpected PUT payload %q", body)
			}
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()
	_, port, err := net.SplitHostPort(server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	s3 := storageEndpoint{host: "example.com", port: port, bucket: "bucket", region: "region", seed: "seed", prefix: prefix, ca: prefix + ".crt"}
	if err := os.WriteFile(s3.ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(prefix+".credentials", []byte("user = \"fixture:dummy\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s3.run(stop, 2*time.Second); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(prefix + ".done"); err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile(prefix + ".log")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(log)), "\n")
	if len(lines) != 4 {
		t.Fatalf("expected one record per worker: %s", log)
	}
	for _, want := range []string{"put 100001 ", "put 200001 ", "get 100001 ", "get 200001 ", "fail exit=0 http=503", "fail exit=0 http=200 wrong seed"} {
		if !strings.Contains(string(log), want) {
			t.Errorf("missing %q in %s", want, log)
		}
	}
	if strings.Count(string(log), " ok 200") != 2 {
		t.Errorf("expected only the valid PUT and GET to succeed: %s", log)
	}
}
