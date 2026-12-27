package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"strings"
	"time"
)

func probeInternal(host string) {
	var cached string
	tick := time.NewTicker(200 * time.Millisecond)
	byName := make(chan string)
	for {
		if cached == "" {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			ips, _ := net.DefaultResolver.LookupIP(ctx, "ip4", host)
			cancel()
			if len(ips) > 0 {
				cached = ips[0].String()
			}
		}
		go func() { byName <- internalVersion(host, time.Second) }()
		byCache := "closed"
		if cached != "" {
			byCache = internalVersion(cached, time.Second)
		}
		version := <-byName
		fmt.Println(time.Now().Unix(), version, byCache)
		<-tick.C
	}
}

func internalVersion(host string, timeout time.Duration) string {
	deadline := time.Now().Add(timeout)
	c, err := net.DialTimeout("tcp4", net.JoinHostPort(host, "9000"), timeout)
	if err != nil {
		return "closed"
	}
	defer c.Close()
	c.SetDeadline(deadline)
	line, err := bufio.NewReader(c).ReadString('\n')
	if err != nil || line == "\n" {
		return "closed"
	}
	fmt.Fprintln(c, "done")
	return strings.TrimSuffix(line, "\n")
}

func holdInternal(host string) {
	c, err := net.Dial("tcp4", net.JoinHostPort(host, "9000"))
	if err != nil {
		log.Fatal(err)
	}
	defer c.Close()
	reader := bufio.NewReader(c)
	line, err := reader.ReadString('\n')
	if err != nil {
		log.Fatal(err)
	}
	fmt.Print(line)
	io.Copy(io.Discard, reader)
	fmt.Println("closed", time.Now().Unix())
}
