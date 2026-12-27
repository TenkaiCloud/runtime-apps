package main

import (
	"context"
	"crypto/rand"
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

const timeout = 3 * time.Second

// A cold worker may need a second DNS lookup before it can reach the broker.
const startup = 15 * time.Second

var ports = []string{"9000", "9001"}

func main() {
	args := os.Args[1:]
	switch {
	case len(args) == 1 && args[0] == "broker":
		log.Fatal(http.ListenAndServe(":8080", broker()))
	case len(args) == 3 && args[0] == "consumer":
		consume(args[1], args[2])
	case len(args) == 2 && args[0] == "report":
		report(args[1])
	case len(args) == 2 && args[0] == "probe":
		for _, port := range ports {
			probe(args[1], port)
		}
	case (len(args) == 1 || len(args) == 2) && args[0] == "observe":
		path := "state"
		if len(args) == 2 {
			path = args[1]
		}
		fmt.Println(strings.TrimSuffix(call("127.0.0.1", path, timeout), "\n"))
	default:
		fmt.Fprintln(os.Stderr, "usage: queue broker | consumer BROKER VERSION | report BROKER | probe CONSUMER | observe [PATH]")
		os.Exit(2)
	}
}

// These GETs mutate the journal. A reused connection could cause Go to replay
// a claim or effect if the connection closes before the response arrives.
var transport = &http.Transport{DisableKeepAlives: true}

func call(host, path string, limit time.Duration) string {
	client := http.Client{Transport: transport, Timeout: limit}
	response, err := client.Get("http://" + net.JoinHostPort(host, "8080") + "/" + path)
	if err != nil {
		log.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		log.Fatalf("%s: %s", path, response.Status)
	}
	data, err := io.ReadAll(response.Body)
	if err != nil {
		log.Fatal(err)
	}
	return string(data)
}

func hostname() string {
	name, err := os.Hostname()
	if err != nil {
		log.Fatal(err)
	}
	return name
}

func report(host string) {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	defer cancel()
	suffix := "/" + hostname() + "/report"
	// Sample release only once. Releasing later permits a new run, not this one.
	released := call(host, "released", startup) == "true"
	call(host, "start"+suffix, 5*time.Second)
	if !released {
		<-ctx.Done()
	}
	if ctx.Err() != nil {
		call(host, "stop"+suffix, 5*time.Second)
		os.Exit(23)
	}
}

func consume(host, version string) {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM)
	defer cancel()
	var id [16]byte
	rand.Read(id[:])
	id[6] = id[6]&0x0f | 0x40
	id[8] = id[8]&0x3f | 0x80
	owner := fmt.Sprintf("%s:%s:%x-%x-%x-%x-%x", version, hostname(), id[:4], id[4:6], id[6:8], id[8:10], id[10:])
	for _, port := range ports {
		listener, err := net.Listen("tcp", ":"+port)
		if err != nil {
			log.Fatal(err)
		}
		go func() {
			for {
				conn, err := listener.Accept()
				if err != nil {
					log.Fatal(err)
				}
				io.WriteString(conn, version+":"+port)
				conn.Close()
			}
		}()
	}
	if strings.HasPrefix(version, "partial") && call(host, "admit/"+version, startup) != "true" {
		os.Exit(1)
	}
	if version == "blocked" && call(host, "released", startup) != "true" {
		os.Exit(42)
	}
	call(host, "start/"+owner+"/-", startup)
	for ctx.Err() == nil {
		job := call(host, "claim/"+owner, timeout)
		if job == "" {
			time.Sleep(150 * time.Millisecond)
			continue
		}
		if strings.HasPrefix(job, "hold") {
			for ctx.Err() == nil && call(host, "released", timeout) != "true" {
				time.Sleep(200 * time.Millisecond)
			}
		}
		suffix := "/" + owner + "/" + job
		// Keep serving both ports during the drain and finish only this delivery.
		if ctx.Err() != nil {
			call(host, "stop"+suffix, timeout)
			time.Sleep(3 * time.Second)
		}
		call(host, "effect"+suffix, timeout)
		if strings.HasPrefix(job, "crash") {
			os.Exit(1)
		}
		call(host, "ack"+suffix, timeout)
	}
}

func probe(host, port string) {
	deadline := time.Now().Add(timeout)
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), timeout)
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetReadDeadline(deadline); err != nil {
		log.Fatal(err)
	}
	if _, err := io.Copy(os.Stdout, conn); err != nil {
		log.Fatal(err)
	}
	fmt.Println()
}
