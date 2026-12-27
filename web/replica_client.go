package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"syscall"
	"time"
)

// Use the socket directly: net/http may retry a GET on a new connection.
type peerConnection struct {
	net.Conn
	reader *bufio.Reader
	host   string
}

func dialPeer(host string, timeout time.Duration) (*peerConnection, error) {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, "8080"), timeout)
	if err != nil {
		var dns *net.DNSError
		if errors.As(err, &dns) {
			log.Fatal(err)
		}
		return nil, err
	}
	return &peerConnection{conn, bufio.NewReader(conn), host}, nil
}

func (c *peerConnection) get(path string, timeout time.Duration) (int, string, error) {
	c.SetDeadline(time.Now().Add(timeout))
	req, err := http.NewRequest("GET", "http://"+net.JoinHostPort(c.host, "8080")+path, nil)
	if err != nil {
		return 0, "", err
	}
	if err := req.Write(c); err != nil {
		return 0, "", err
	}
	r, err := http.ReadResponse(c.reader, req)
	if err != nil {
		return 0, "", err
	}
	defer r.Body.Close()
	b, err := io.ReadAll(r.Body)
	return r.StatusCode, string(b), err
}

func readPeer(host, path string) {
	c, err := dialPeer(host, 3*time.Second)
	if err != nil {
		if path == "closed" {
			fmt.Println(err)
			return
		}
		log.Fatal(err)
	}
	defer c.Close()
	if path == "closed" {
		log.Fatal("connected to ", host)
	}
	status, body, err := c.get(path, 3*time.Second)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(status, body)
}

func sampleWork(host string) {
	start := time.Now()
	for time.Since(start) < 7*time.Second {
		ms := time.Since(start).Milliseconds()
		c, err := dialPeer(host, 400*time.Millisecond)
		if err != nil {
			fmt.Println(ms, "-", err)
		} else {
			status, body, err := c.get("/work", 400*time.Millisecond)
			c.Close()
			if err != nil || status != 200 {
				log.Fatalf("work: %d %v", status, err)
			}
			fmt.Println(ms, body)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// Leave this socket idle while the harness samples fresh connections.
func holdWork(host string) {
	c, err := dialPeer(host, 2*time.Second)
	if err != nil {
		log.Fatal(err)
	}
	defer c.Close()
	check := func(stage string) {
		status, body, err := c.get("/work", 2*time.Second)
		if err != nil || status != 200 {
			log.Fatalf("held work %s: %d %v", stage, status, err)
		}
		fmt.Println(body, c.LocalAddr(), stage)
	}
	check("initial")
	controls(func(command string) bool {
		stage, ok := strings.CutPrefix(command, "check ")
		if !ok || stage == "" {
			return command == "done"
		}
		check(stage)
		return true
	})
	time.Sleep(3 * time.Minute)
	log.Fatal("held connection never released")
}

type startupState struct {
	Instance string       `json:"instance"`
	Checks   [][2]float64 `json:"checks"`
	Port     int          `json:"port"`
}

func observeRestart(host string) {
	c, err := dialPeer(host, 2*time.Second)
	if err != nil {
		log.Fatal(err)
	}
	status, body, err := c.get("/state", 2*time.Second)
	if err != nil || status != 200 || !json.Valid([]byte(body)) {
		log.Fatalf("state: %d %v %s", status, err, body)
	}
	fmt.Println(body)
	c.SetReadDeadline(time.Now().Add(30 * time.Second))
	_, err = c.reader.ReadByte()
	c.Close()
	switch {
	case errors.Is(err, io.EOF):
		fmt.Println("EOF")
	case errors.Is(err, syscall.ECONNRESET):
		fmt.Println("RST")
	default:
		log.Fatalf("expected EOF or reset: %v", err)
	}
	for start := time.Now(); time.Since(start) < 180*time.Second; {
		ms := time.Since(start).Milliseconds()
		c, err := dialPeer(host, 600*time.Millisecond)
		if err == nil {
			status, body, err = c.get("/state", 600*time.Millisecond)
			c.Close()
			if err == nil {
				var state startupState
				if status != 200 || json.Unmarshal([]byte(body), &state) != nil {
					log.Fatalf("state: %d %s", status, body)
				}
				fmt.Println(ms, body)
				for _, check := range state.Checks {
					if check[1] == 200 {
						return
					}
				}
			}
		}
		if err != nil {
			fmt.Println(ms, "-", err)
		}
		time.Sleep(200 * time.Millisecond)
	}
	log.Fatal("no successful startup check through the Service")
}
