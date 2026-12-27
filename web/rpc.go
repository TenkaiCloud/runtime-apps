package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"errors"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"time"
)

func startRPC(stop <-chan struct{}) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		log.Fatal(err)
	}
	cert := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "application.test"},
		DNSNames:     []string{"application.test"},
		NotBefore:    time.Now(),
		NotAfter:     time.Now().Add(30 * 24 * time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if err != nil {
		log.Fatal(err)
	}
	server := &http.Server{
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}},
		Protocols: new(http.Protocols),
		Handler:   rpc(stop),
	}
	server.Protocols.SetHTTP2(true)
	for _, addr := range []string{":8444", ":8445"} {
		listener, err := net.Listen("tcp", addr)
		if err != nil {
			log.Fatal(err)
		}
		if addr == ":8445" {
			listener = proxyListener{listener}
		}
		go func() { log.Fatal(server.ServeTLS(listener, "", "")) }()
	}
}

func rpc(stop <-chan struct{}) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/grpc")
		w.Header().Set("Trailer", "Grpc-Status")
		if _, err := io.Copy(w, r.Body); err != nil {
			return
		}
		// The client waits for a DATA frame before it starts the pause.
		if err := http.NewResponseController(w).Flush(); err != nil {
			return
		}
		if r.URL.Path == "/probe.Service/Hold" {
			select {
			case <-stop:
			case <-r.Context().Done():
				return
			}
		}
		w.Header().Set("Grpc-Status", "0")
	})
}

type proxyListener struct{ net.Listener }

func (l proxyListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &proxyConn{Conn: c}, nil
}

type proxyConn struct {
	net.Conn
	started bool
}

// Parse on the first TLS read so a partial header cannot stall Accept.
func (c *proxyConn) Read(p []byte) (int, error) {
	if !c.started {
		var header [16]byte
		if _, err := io.ReadFull(c.Conn, header[:]); err != nil {
			return 0, err
		}
		size := binary.BigEndian.Uint16(header[14:])
		// PROXY command over TCP/IPv4 has 12 address bytes plus optional TLVs.
		if string(header[:14]) != "\r\n\r\n\x00\r\nQUIT\n\x21\x11" || size < 12 {
			return 0, errors.New("expected PROXY v2 TCP/IPv4")
		}
		if _, err := io.CopyN(io.Discard, c.Conn, int64(size)); err != nil {
			return 0, err
		}
		c.started = true
	}
	return c.Conn.Read(p)
}
