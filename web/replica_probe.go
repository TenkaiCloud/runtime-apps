package main

import (
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"strings"
	"time"
)

func probeReplica(address, duration string) {
	limit, err := time.ParseDuration(duration)
	if err != nil || limit <= 0 {
		log.Fatal("expected a positive duration")
	}
	end := time.Now().Add(limit)
	for seq := 1; time.Now().Before(end); seq++ {
		if _, err := os.Stat("/tmp/tenkai-stop"); err == nil {
			return
		} else if !os.IsNotExist(err) {
			log.Fatal(err)
		}
		started := time.Now().UnixMilli()
		ping := fmt.Sprintf("ping-%d", seq)
		reply, err := pingReplica(address, ping)
		ended := time.Now().UnixMilli()
		status, detail := "ok", reply
		if err != nil {
			status, detail = "fail", fmt.Sprintf("%T:%.100s", err, strings.ReplaceAll(err.Error(), "\n", " "))
		} else if reply != "pong:"+ping {
			status, detail = "fail", fmt.Sprintf("unexpected=%q", reply)
		}
		if _, err := fmt.Println("tcp", seq, started, ended, status, detail); err != nil {
			log.Fatal(err)
		}
	}
}

func pingReplica(address, ping string) (string, error) {
	const timeout = 2 * time.Second
	c, err := net.DialTimeout("tcp4", address, timeout)
	if err != nil {
		return "", err
	}
	defer c.Close()
	c.SetWriteDeadline(time.Now().Add(timeout))
	if _, err := fmt.Fprintln(c, ping); err != nil {
		return "", err
	}
	var reply strings.Builder
	var chunk [256]byte
	for {
		c.SetReadDeadline(time.Now().Add(timeout))
		n, err := c.Read(chunk[:])
		reply.Write(chunk[:n])
		if err == io.EOF || (n > 0 && chunk[n-1] == '\n') {
			return strings.TrimSpace(reply.String()), nil
		}
		if err != nil {
			return "", err
		}
	}
}
