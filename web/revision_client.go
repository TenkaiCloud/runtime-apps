package main

import (
	"context"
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

func getRevision(host, port string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort(host, port)+"/", nil)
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
	var interval time.Duration
	switch mode {
	case "apply":
		interval = 200 * time.Millisecond
	case "withdrawal":
		interval = 500 * time.Millisecond
	default:
		log.Fatal("expected apply or withdrawal")
	}
	for {
		stamp := time.Now().UnixMilli()
		body, err := getRevision(service, "8080")
		// Apply records when the request started, withdrawal when it answered.
		if mode == "withdrawal" {
			stamp = time.Now().UnixMilli()
		}
		if err != nil {
			fmt.Println(stamp, "error", err)
		} else {
			fmt.Println(stamp, body)
		}
		time.Sleep(interval)
	}
}

func probeRevision(host, port string) error {
	if net.ParseIP(host) == nil || (port != "8080" && port != "9090") {
		return errors.New("expected Pod IP and port 8080 or 9090")
	}
	body, err := getRevision(host, port)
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
