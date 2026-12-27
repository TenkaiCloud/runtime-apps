package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const half = 524288

func serveDrain(host string) {
	gate := make(chan struct{})
	release := sync.OnceFunc(func() { close(gate) })
	var stop atomic.Int32
	controls(func(command string) bool {
		if command != "release" {
			return false
		}
		release()
		return true
	})
	body := make([]byte, half)
	for i := range body {
		body[i] = byte(i)
	}
	web := &http.Server{Addr: ":8080", Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wait := func() {
			select {
			case <-gate:
			case <-r.Context().Done():
				panic(http.ErrAbortHandler)
			case <-time.After(240 * time.Second):
				panic(http.ErrAbortHandler)
			}
		}
		switch {
		case r.Method == "GET" && (r.URL.Path == "/download" || r.URL.Path == "/cut"):
			w.Header().Set("Connection", "close")
			w.Header().Set("Content-Length", strconv.Itoa(2*half))
			w.Write(body)
			if http.NewResponseController(w).Flush() != nil || r.URL.Path == "/cut" {
				return
			}
			wait()
			w.Write(body)
		case r.Method == "POST" && r.URL.Path == "/upload" && r.ContentLength >= half:
			hash := sha256.New()
			if _, err := io.CopyN(hash, r.Body, half); err != nil {
				panic(http.ErrAbortHandler)
			}
			// The peer waits for both markers before sending the remaining bytes.
			w.WriteHeader(100)
			wait()
			w.WriteHeader(100)
			n, err := io.Copy(hash, r.Body)
			if err != nil {
				panic(http.ErrAbortHandler)
			}
			w.Header().Set("Connection", "close")
			fmt.Fprintf(w, `[%d,"%x",%d]`, half+n, hash.Sum(nil), stop.Load())
		case r.Method == "GET" && r.URL.Path != "/release":
			io.WriteString(w, host)
		default:
			http.NotFound(w, r)
		}
	})}
	term := make(chan os.Signal, 1)
	signal.Notify(term, syscall.SIGTERM)
	go func() {
		if err := web.ListenAndServe(); err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()
	sig := (<-term).(syscall.Signal)
	stop.Store(int32(sig))
	fmt.Printf("signal %s %d %.6f\n", host, sig, float64(time.Now().UnixNano())/1e9)
	release()
	// ListenAndServe returns before active uploads have received their final reply.
	if err := web.Shutdown(context.Background()); err != nil {
		log.Fatal(err)
	}
}
