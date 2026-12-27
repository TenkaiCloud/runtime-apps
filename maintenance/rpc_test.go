package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestHoldWaitsForShutdown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stop := make(chan struct{})
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/probe.Service/Hold", strings.NewReader("frame"))
		go rpc(stop).ServeHTTP(w, r)
		synctest.Wait()
		if !w.Flushed || w.Body.String() != "frame" || w.Header().Get("Grpc-Status") != "" {
			t.Error("expected the frame without a final status before shutdown")
		}
		close(stop)
		synctest.Wait()
		if w.Header().Get("Grpc-Status") != "0" {
			t.Error("missing final status after shutdown")
		}
	})
}

func TestHoldThroughProxy(t *testing.T) {
	stop := make(chan struct{})
	server := httptest.NewUnstartedServer(rpc(stop))
	server.Listener = proxyListener{server.Listener}
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()
	client := server.Client()
	client.Timeout = 5 * time.Second
	if resp, err := client.Get(server.URL); err == nil {
		resp.Body.Close()
		t.Fatal("accepted bare TLS on the PROXY listener")
	}
	transport := client.Transport.(*http.Transport).Clone()
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := new(net.Dialer).DialContext(ctx, network, address)
		if err != nil {
			return nil, err
		}
		// A TCP/IPv4 address pair and ports, followed by a NOOP TLV.
		const header = "\r\n\r\n\x00\r\nQUIT\n\x21\x11\x00\x10" +
			"\x7f\x00\x00\x01\x7f\x00\x00\x02\x12\x34\x20\xfd\x04\x00\x01\x00"
		if _, err := io.WriteString(conn, header); err != nil {
			conn.Close()
			return nil, err
		}
		return conn, nil
	}
	client.Transport = transport
	const frame = "\x00\x00\x00\x00\x04\x0a\x02OK"
	resp, err := client.Post(server.URL+"/probe.Service/Hold", "application/grpc", strings.NewReader(frame))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.ProtoMajor != 2 || resp.Header.Get("Content-Type") != "application/grpc" {
		t.Fatalf("unexpected response: %s %v", resp.Proto, resp.Header)
	}
	buf := make([]byte, len(frame))
	if _, err := io.ReadFull(resp.Body, buf); err != nil || string(buf) != frame {
		t.Fatalf("frame before shutdown: %x, %v", buf, err)
	}
	close(stop)
	rest, err := io.ReadAll(resp.Body)
	if err != nil || len(rest) != 0 || resp.Trailer.Get("Grpc-Status") != "0" {
		t.Fatalf("end of stream: %x, %v, %v", rest, resp.Trailer, err)
	}
}
