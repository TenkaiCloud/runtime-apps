package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"time"
)

// Each sample must let the Service select a backend again. A persistent
// connection could hide a revision for the entire rollout.
var revisionTransport = &http.Transport{DisableKeepAlives: true}

func getRevision(host, port, path string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort(host, port)+path, nil)
	if err != nil {
		return "", err
	}
	resp, err := revisionTransport.RoundTrip(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unexpected HTTP status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	return string(body), err
}

func runRevisionClient(mode, service string) {
	port, path := "8080", "/"
	interval := 200 * time.Millisecond
	switch mode {
	case "apply":
	case "recovery":
		port, path = "80", "/api"
	case "withdrawal":
		interval = 500 * time.Millisecond
	default:
		log.Fatal("expected apply, recovery or withdrawal")
	}
	for {
		stamp := time.Now().UnixMilli()
		body, err := getRevision(service, port, path)
		// Only withdrawal measures when the response arrived rather than when the request started.
		if mode == "withdrawal" {
			stamp = time.Now().UnixMilli()
		}
		if mode == "recovery" && err == nil {
			body, err = recoverySample([]byte(body))
		}
		if err != nil {
			fmt.Println(stamp, "error", err)
		} else {
			fmt.Println(stamp, body)
		}
		time.Sleep(interval)
	}
}

func recoverySample(body []byte) (string, error) {
	var reply struct {
		Hostname   string `json:"hostname"`
		RemoteAddr string `json:"remoteAddr"`
	}
	if err := json.Unmarshal(body, &reply); err != nil {
		return "", err
	}
	if reply.Hostname == "" {
		return "", errors.New("missing whoami hostname")
	}
	// Only whoami v1.11 reports the peer address. Hash the original bytes, including the final newline.
	version := "A"
	if reply.RemoteAddr != "" {
		version = "B"
	}
	return fmt.Sprintf("%s %s %x", reply.Hostname, version, sha256.Sum256(body)), nil
}

func probeRevision(host, port string) error {
	if net.ParseIP(host) == nil || (port != "8080" && port != "9090") {
		return errors.New("expected Pod IP and port 8080 or 9090")
	}
	body, err := getRevision(host, port, "/")
	if err != nil {
		return err
	}
	other := "9090"
	if port == "9090" {
		other = "8080"
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, other), time.Second)
	if err == nil {
		conn.Close()
		return fmt.Errorf("peer reached the other port %s", other)
	}
	// Apply listens on both ports. A refusal does not prove NetworkPolicy dropped the packet.
	var networkError net.Error
	if !errors.As(err, &networkError) || !networkError.Timeout() {
		return err
	}
	fmt.Println(body)
	return nil
}
