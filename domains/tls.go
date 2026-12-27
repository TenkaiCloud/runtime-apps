package main

import (
	"bufio"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
)

// Peek can buffer the ClientHello along with the PROXY header. TLS must read
// from that same buffer even when the connection has no PROXY header.
type bufferedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c bufferedConn) Read(p []byte) (int, error) { return c.r.Read(p) }

func answer(raw net.Conn, config *tls.Config, custom bool) {
	defer raw.Close()
	raw.SetDeadline(time.Now().Add(5 * time.Second))
	r := bufio.NewReader(raw)
	visitor, err := readVisitor(r, custom)
	if err != nil {
		return
	}
	conn := tls.Server(bufferedConn{raw, r}, config)
	defer conn.Close()
	if _, err := http.ReadRequest(bufio.NewReader(conn)); err != nil {
		return
	}
	if custom {
		visitor = "app-tls visitor=" + visitor + "\n"
	}
	fmt.Fprintf(conn, "HTTP/1.1 200 OK\r\nConnection: close\r\nContent-Type: text/plain\r\n\r\n%s", visitor)
}

func readVisitor(r *bufio.Reader, custom bool) (string, error) {
	first, err := r.Peek(1)
	if err != nil {
		return "", err
	}
	if first[0] != '\r' {
		return "none", nil
	}
	var header [16]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return "", err
	}
	if string(header[:12]) != "\r\n\r\n\x00\r\nQUIT\n" || header[12] != 0x21 {
		return "", errors.New("expected PROXY v2 command")
	}
	length := int(binary.BigEndian.Uint16(header[14:]))
	// The length covers both endpoints, ports and any optional TLVs.
	switch {
	case header[13] == 0x11 && length >= 12:
		var source [4]byte
		if _, err := io.ReadFull(r, source[:]); err != nil {
			return "", err
		}
		_, err = r.Discard(length - 4)
		return net.IP(source[:]).String(), err
	case custom && header[13] == 0x21 && length >= 36:
		_, err = r.Discard(length)
		return "other", err
	default:
		return "", errors.New("unsupported PROXY v2 address")
	}
}
