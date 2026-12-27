package main

import (
	"bufio"
	"crypto/sha256"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"
)

const socket = "/tmp/web.sock"

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		args = []string{"gateway"}
	}
	switch args[0] {
	case "gateway":
		if err := runGateway(args[1:]); err != nil {
			log.Fatal(err)
		}
	case "domains":
		if err := runDomains(args[1:]); err != nil {
			log.Fatal(err)
		}
	case "routing":
		runRouting(args[1:])
	case "maintenance":
		runMaintenance(args[1:])
	case "readiness":
		runReadiness(args[1:])
	case "control":
		if len(args) < 2 {
			log.Fatal("missing control command")
		}
		conn, err := net.DialTimeout("unix", socket, 3*time.Second)
		if err != nil {
			log.Fatal(err)
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(3 * time.Second))
		fmt.Fprintln(conn, strings.Join(args[1:], " "))
		if line, err := bufio.NewReader(conn).ReadString('\n'); err != nil || line != "ok\n" {
			log.Fatal("control failed")
		}
	default:
		log.Fatal("usage: web gateway|domains|routing|maintenance|readiness|control ...")
	}
}

func runReadiness(args []string) {
	host, err := os.Hostname()
	if err != nil {
		log.Fatal(err)
	}
	if len(args) == 3 {
		switch args[0] {
		case "image":
			if args[1] == "original" || args[1] == "broken" {
				log.Fatal(http.ListenAndServe(":8080", image(args[1], args[2])))
			}
		case "watch":
			runRevisionClient(args[1], args[2])
		case "get":
			if err := probeRevision(args[1], args[2]); err != nil {
				log.Fatal(err)
			}
			return
		case "read":
			readPeer(args[1], args[2])
			return
		case "transfer":
			runTransfer(args[1], args[2])
			return
		}
	}
	if len(args) == 2 {
		switch args[0] {
		case "survivor":
			printSurvivor(args[1])
		case "sample":
			sampleWork(args[1])
		case "hold":
			holdWork(args[1])
		case "restart":
			observeRestart(args[1])
		default:
			log.Fatal("unknown readiness client")
		}
		return
	}
	if len(args) == 1 {
		switch args[0] {
		case "apply", "withdrawal":
			serveRevision(host, args[0] == "apply")
		case "replica":
			web := newReplica(host)
			controls(web.change)
			log.Fatal(http.ListenAndServe(":8080", web))
		case "drain":
			serveDrain(host)
			return
		}
	}
	log.Fatal("usage: web readiness apply|withdrawal|replica|drain|image|watch|get|read|transfer|survivor|sample|hold|restart ...")
}

// A filesystem socket keeps controls out of the Pod network, including its loopback.
func controls(change func(string) bool) {
	os.Remove(socket)
	listener, err := net.Listen("unix", socket)
	if err != nil {
		log.Fatal(err)
	}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				log.Fatal(err)
			}
			conn.SetDeadline(time.Now().Add(3 * time.Second))
			line, err := bufio.NewReader(conn).ReadString('\n')
			if err == nil && change(strings.TrimSuffix(line, "\n")) {
				fmt.Fprintln(conn, "ok")
				// Acknowledge before terminating the process and its open sockets.
				if line == "exit\n" {
					os.Exit(1)
				}
				if line == "done\n" {
					os.Exit(0)
				}
			}
			conn.Close()
		}
	}()
}

func serveRevision(host string, apply bool) {
	mode, ok := os.LookupEnv("MODE")
	if !ok {
		log.Fatal("missing MODE")
	}
	var ready atomic.Bool
	ready.Store(strings.HasPrefix(mode, "serve:"))
	if apply {
		port := os.Getenv("PORT")
		if port != "8080" && port != "9090" {
			log.Fatal("expected PORT 8080 or 9090")
		}
		ready.Store(port == "8080")
	}
	controls(func(command string) bool {
		if command != "ready" {
			return false
		}
		ready.Store(true)
		return true
	})
	listen := func(port string) {
		identity := host
		if apply {
			identity += " " + port
		}
		reply := fmt.Sprintf("%s %x", identity, sha256.Sum256([]byte(mode)))
		log.Fatal(http.ListenAndServe(":"+port, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" {
				w.WriteHeader(405)
				return
			}
			if r.URL.Path == "/ready" && !ready.Load() {
				w.WriteHeader(503)
			}
			fmt.Fprint(w, reply)
		})))
	}
	// Both listeners must exist or a closed port could mask a broken NetworkPolicy.
	if apply {
		go listen("9090")
	}
	listen("8080")
}
