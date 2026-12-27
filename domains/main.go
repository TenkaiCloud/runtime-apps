package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(args []string) error {
	switch {
	case len(args) == 3 && args[0] == "probe":
		return probe(args[1], args[2])
	case len(args) == 2 && args[0] == "gateway":
		cert, err := applicationCertificate()
		if err != nil {
			return err
		}
		return serve(args[1], "8444", cert, false)
	case len(args) == 2 && args[0] == "custom":
		cert, err := base64.StdEncoding.DecodeString(os.Getenv("TLS_CERT_BASE64"))
		if err != nil {
			return err
		}
		key, err := base64.StdEncoding.DecodeString(os.Getenv("TLS_KEY_BASE64"))
		if err != nil {
			return err
		}
		pair, err := tls.X509KeyPair(cert, key)
		if err != nil {
			return err
		}
		return serve("app-http", args[1], pair, true)
	default:
		return errors.New("usage: domains gateway NAME | custom TLS_PORT | probe LOCAL PEER")
	}
}

func applicationCertificate() (tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	now := time.Now()
	template := &x509.Certificate{
		Subject:   pkix.Name{CommonName: "application.test"},
		DNSNames:  []string{"application.test"},
		NotBefore: now, NotAfter: now.Add(30 * 24 * time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, nil
}

func serve(name, tlsPort string, cert tls.Certificate, custom bool) error {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	listener, err := net.Listen("tcp", ":"+tlsPort)
	if err != nil {
		return err
	}
	defer listener.Close()
	config := &tls.Config{Certificates: []tls.Certificate{cert}}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				log.Fatal(err)
			}
			go answer(conn, config, custom)
		}
	}()
	return http.ListenAndServe(":"+port, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%s %s", name, r.RequestURI)
	}))
}
