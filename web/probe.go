package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
)

func probe(local, peer string) error {
	client := http.Client{Timeout: 15 * time.Second}
	external, err := client.Get("https://example.com/")
	if err != nil {
		return err
	}
	external.Body.Close()
	fmt.Println(external.StatusCode)
	if external.StatusCode != http.StatusOK {
		return fmt.Errorf("example.com: %s", external.Status)
	}

	client.Timeout = 5 * time.Second
	internal, err := client.Get("http://" + net.JoinHostPort(local, "8080") + "/")
	if err != nil {
		return err
	}
	defer internal.Body.Close()
	if internal.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", local, internal.Status)
	}
	body, err := io.ReadAll(internal.Body)
	if err != nil {
		return err
	}
	fmt.Println(string(body))

	for _, target := range []struct{ host, port string }{{peer, "8080"}, {"kubernetes.default.svc.cluster.local", "443"}} {
		// A DNS failure is not evidence that network policy blocked the connection.
		ip, err := net.ResolveIPAddr("ip4", target.host)
		if err != nil {
			return err
		}
		conn, err := net.DialTimeout("tcp4", net.JoinHostPort(ip.String(), target.port), 3*time.Second)
		if err == nil {
			conn.Close()
			return fmt.Errorf("unexpected connection to %s:%s", target.host, target.port)
		}
		fmt.Println(target.host, "blocked")
	}
	return nil
}
