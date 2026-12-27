package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(listener.Addr().(*net.TCPAddr).Port)
	log.Fatal(http.Serve(listener, http.HandlerFunc(panel)))
}

func panel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	switch r.URL.Path {
	case "/api/v1/version":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		io.WriteString(w, "4.0.0-beta.420")
	case "/api/v1/teams/current":
		auth, key := r.Header.Get("Authorization"), r.Header.Get("X-Api-Key")
		if !privateCredentials("http://"+r.Host+r.RequestURI, strings.TrimPrefix(auth, "Bearer "), key) {
			http.Error(w, "could not verify that curl kept credentials out of argv", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"method": r.Method, "auth": auth, "apiKey": key})
	case "/api/v1/oversized":
		w.Header().Set("Content-Type", "application/octet-stream")
		// Force chunked HTTP/1.1 before sending any data. A known length would let curl reject the body up front.
		w.(http.Flusher).Flush()
		chunk := bytes.Repeat([]byte{'A'}, 65536)
		for range 100 {
			if _, err := w.Write(chunk); err != nil {
				return
			}
		}
	default:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		io.WriteString(w, `{"message":"Unauthorized"}`)
	}
}

// Inspect curl while it waits for our reply. An unreadable or missing client proves nothing.
func privateCredentials(url, token, key string) bool {
	paths, _ := filepath.Glob("/proc/[0-9]*/cmdline")
	for _, path := range paths {
		args, err := os.ReadFile(path)
		if err != nil || !bytes.Contains(args, []byte("\x00"+url+"\x00")) {
			continue
		}
		name, _, _ := bytes.Cut(args, []byte{0})
		if filepath.Base(string(name)) == "curl" {
			return (token == "" || !bytes.Contains(args, []byte(token))) && (key == "" || !bytes.Contains(args, []byte(key)))
		}
	}
	return false
}
