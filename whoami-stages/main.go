package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
)

func main() {
	stage := cmp.Or(os.Getenv("FIXTURE_STAGE"), "unknown")
	host := cmp.Or(os.Getenv("HOST"), "0.0.0.0")
	port := cmp.Or(os.Getenv("PORT"), "8080")
	listener, err := net.Listen("tcp", net.JoinHostPort(host, port))
	if err != nil {
		log.Fatal(err)
	}

	body, err := json.Marshal(map[string]string{"service": "whoami-stages", "stage": stage})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("whoami-stages %s listening on %s:%s\n", stage, host, port)
	log.Fatal(http.Serve(listener, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(body)
	})))
}
