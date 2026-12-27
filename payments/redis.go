package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/url"
	"os"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func binding(raw, host string) (string, bool) {
	// Parse errors can contain the full URL. Never propagate them to the CLI.
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "redis" || u.User.Username() != "tenkai" || host == "" || u.Hostname() != host || u.Port() != "6379" || u.Path != "/0" {
		return "", false
	}
	password, ok := u.User.Password()
	return password, ok && password != ""
}

type client struct {
	net.Conn
	r *bufio.Reader
}

func connect(host string, crash bool) client {
	password, ok := binding(os.Getenv("REDIS_URL"), host)
	if !ok {
		log.Fatal("invalid REDIS_URL binding")
	}
	started := time.Now()
	unreachable := []int64{}
	for {
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, "6379"), 5*time.Second)
		if err == nil {
			c := client{conn, bufio.NewReader(conn)}
			c.expect(denied("NOAUTH"), "PING")
			c.expect("OK", "AUTH", "tenkai", password)
			c.expect("PONG", "PING")
			if crash {
				json.NewEncoder(os.Stdout).Encode(map[string]any{"unreachableMs": unreachable, "pongMs": time.Since(started).Milliseconds()})
			}
			return c
		}
		// After a crash the Service route can lag readiness. Never replay a command.
		if !crash || !errors.Is(err, syscall.EHOSTUNREACH) || len(unreachable) == 9 {
			log.Fatal("Redis connection failed")
		}
		unreachable = append(unreachable, time.Since(started).Milliseconds())
		time.Sleep(time.Second)
	}
}

func (c client) call(args ...string) any {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, arg := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(arg), arg)
	}
	// The consumer can sit idle longer than the I/O timeout before SIGTERM.
	if err := c.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		log.Fatal("cannot set Redis deadline")
	}
	if _, err := io.WriteString(c.Conn, b.String()); err != nil {
		log.Fatal(args[0], " write failed")
	}
	value, err := readReply(c.r)
	if err != nil {
		log.Fatal(args[0], " failed")
	}
	if _, refused := value.(denied); refused && args[0] != "PING" && args[0] != "ACL" {
		log.Fatal(args[0], " denied")
	}
	return value
}

func (c client) expect(want any, args ...string) {
	if !reflect.DeepEqual(c.call(args...), want) {
		log.Fatal("unexpected reply to ", args[0])
	}
}

// Only these two ACL errors are expected. Discard all server error text.
type denied string

var invalid = errors.New("invalid RESP2 reply")

func readReply(r *bufio.Reader) (any, error) {
	line, err := r.ReadString('\n')
	if err != nil || len(line) < 3 || !strings.HasSuffix(line, "\r\n") {
		return nil, invalid
	}
	value := line[1 : len(line)-2]
	switch line[0] {
	case '+':
		return value, nil
	case '-':
		code, _, _ := strings.Cut(value, " ")
		if code == "NOAUTH" || code == "NOPERM" {
			return denied(code), nil
		}
		return nil, invalid
	case ':':
		return strconv.Atoi(value)
	case '*', '$':
		n, err := strconv.Atoi(value)
		if err != nil || n < -1 || n > 1<<20 {
			return nil, invalid
		}
		if n == -1 {
			return nil, nil
		}
		if line[0] == '$' {
			buf := make([]byte, n+2)
			if _, err := io.ReadFull(r, buf); err != nil || string(buf[n:]) != "\r\n" {
				return nil, invalid
			}
			return string(buf[:n]), nil
		}
		items := make([]any, n)
		for i := range items {
			items[i], err = readReply(r)
			if err != nil {
				return nil, err
			}
		}
		return items, nil
	}
	return nil, invalid
}
