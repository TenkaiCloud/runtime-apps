package main

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func runMaintenance(args []string) {
	if len(args) == 2 && args[0] == "probe" {
		if err := probeMaintenance(args[1]); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(args) != 1 {
		log.Fatal("usage: web maintenance NAME | probe HOST")
	}
	stop, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	defer cancel()
	startRPC(stop.Done())
	web := &http.Server{Addr: ":8080", Handler: application(args[0], stop.Done())}
	go func() {
		if err := web.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()
	<-stop.Done()
	// Shutdown does not track hijacked sockets or either TLS listener. Give
	// them the same eight seconds as the upload that resumes after TERM.
	drain, cancelDrain := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancelDrain()
	web.Shutdown(drain)
	<-drain.Done()
}

func application(name string, stop <-chan struct{}) http.Handler {
	half := bytes.Repeat([]byte("abcd"), 131072)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
			websocket(w, r, stop)
			return
		}
		switch r.RequestURI {
		case "/download":
			w.Header().Set("Content-Length", "1048576")
			if _, err := w.Write(half); err != nil {
				return
			}
			if err := http.NewResponseController(w).Flush(); err != nil {
				return
			}
			select {
			case <-stop:
				w.Write(half)
			case <-r.Context().Done():
			}
			return
		case "/upload":
			hash := sha256.New()
			n, err := io.Copy(hash, r.Body)
			if err != nil {
				http.Error(w, "incomplete upload", 400)
				return
			}
			fmt.Fprintf(w, "%d:%x", n, hash.Sum(nil))
			return
		case "/":
			// The gateway must replace the application's misleading origin.
			if name == "Shop" {
				w.Header().Set("Retry-After", "300")
				w.Header().Set("X-Tenkai-Origin", "maintenance:via_upstream")
				w.WriteHeader(http.StatusServiceUnavailable)
			}
		}
		io.WriteString(w, name)
	})
}

func websocket(w http.ResponseWriter, r *http.Request, stop <-chan struct{}) {
	conn, _, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return
	}
	defer conn.Close()
	accept := sha1.Sum([]byte(r.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	fmt.Fprintf(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n", base64.StdEncoding.EncodeToString(accept[:]))
	conn.Write([]byte{0x81, 2, 'O', 'K'})
	<-stop
	conn.Write([]byte{0x88, 2, 0x03, 0xe8}) // Normal closure, code 1000.
}

func probeMaintenance(host string) error {
	client := http.Client{Timeout: 4 * time.Second}
	resp, err := client.Get("http://" + net.JoinHostPort(host, "8080") + "/")
	if err != nil {
		switch {
		case errors.Is(err, syscall.ECONNREFUSED):
			fmt.Println("blocked ECONNREFUSED")
		case errors.Is(err, syscall.EHOSTUNREACH):
			fmt.Println("blocked EHOSTUNREACH")
		case errors.Is(err, context.DeadlineExceeded), errors.Is(err, syscall.ETIMEDOUT):
			fmt.Println("blocked ETIMEDOUT")
		default:
			return err
		}
		return nil
	}
	defer resp.Body.Close()
	// Shop deliberately serves its name with a 503.
	_, err = io.Copy(os.Stdout, resp.Body)
	return err
}
