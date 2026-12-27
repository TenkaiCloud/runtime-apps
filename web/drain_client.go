package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"sync"
	"time"
)

type transferResult struct {
	Host   string  `json:"host"`
	Kind   string  `json:"kind"`
	Start  float64 `json:"start"`
	End    float64 `json:"end"`
	Status int     `json:"status"`
	Length int64   `json:"length"`
	Hash   string  `json:"hash"`
	Signal *int    `json:"signal,omitempty"`
	Error  string  `json:"error,omitempty"`
}

// A Transport could reconnect or retry a GET on another replica after discovery.
type drainPeer struct {
	net.Conn
	timeout time.Duration
	reader  *bufio.Reader
	addr    string
	host    string
}

// The harness can inspect the retiring Pods between the two halves. A deadline
// set at discovery would charge that wait against the next socket operation.
func (p *drainPeer) Read(b []byte) (int, error) {
	p.SetReadDeadline(time.Now().Add(p.timeout))
	return p.Conn.Read(b)
}

func (p *drainPeer) Write(b []byte) (int, error) {
	p.SetWriteDeadline(time.Now().Add(p.timeout))
	return p.Conn.Write(b)
}

func connectDrain(service string, timeout time.Duration) *drainPeer {
	addr := net.JoinHostPort(service, "8080")
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		log.Fatal(err)
	}
	p := &drainPeer{Conn: conn, timeout: timeout, addr: addr}
	p.reader = bufio.NewReader(p)
	r, err := p.get("")
	if err != nil {
		log.Fatal(err)
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		log.Fatal(r.Status)
	}
	host, err := io.ReadAll(r.Body)
	if err != nil {
		log.Fatal(err)
	}
	p.host = string(host)
	return p
}

func (p *drainPeer) get(path string) (*http.Response, error) {
	if _, err := fmt.Fprintf(p, "GET /%s HTTP/1.1\r\nHost: %s\r\n\r\n", path, p.addr); err != nil {
		return nil, err
	}
	return http.ReadResponse(p.reader, nil)
}

func printSurvivor(service string) {
	p := connectDrain(service, 3*time.Second)
	defer p.Close()
	fmt.Println(p.host)
}

func runTransfer(service, kind string) {
	finish := make(chan struct{})
	switch kind {
	case "upload":
		// The server's release allows the download to finish. Keep the upload
		// active until the harness has inspected the retiring Pods.
		release := sync.OnceFunc(func() { close(finish) })
		controls(func(command string) bool {
			if command != "finish" {
				return false
			}
			release()
			return true
		})
	case "download", "cut":
	default:
		log.Fatal("expected upload, download or cut")
	}
	peers := make(map[string]*drainPeer)
	for range 40 {
		p := connectDrain(service, 250*time.Second)
		if peers[p.host] != nil {
			p.Close()
			continue
		}
		peers[p.host] = p
		if len(peers) == 2 {
			break
		}
	}
	if len(peers) != 2 {
		log.Fatal("could not reach two distinct replicas")
	}
	var wg sync.WaitGroup
	for _, p := range peers {
		wg.Go(func() {
			row := transferResult{Host: p.host, Kind: kind, Start: float64(time.Now().UnixNano()) / 1e9}
			var err error
			if kind == "upload" {
				err = p.upload(&row, finish)
			} else {
				err = p.download(&row)
			}
			p.Close()
			row.End = float64(time.Now().UnixNano()) / 1e9
			if err != nil {
				row.Error = err.Error()
			}
			if err := json.NewEncoder(os.Stdout).Encode(row); err != nil {
				log.Fatal(err)
			}
		})
	}
	wg.Wait()
}

func (p *drainPeer) download(row *transferResult) error {
	r, err := p.get(row.Kind)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	row.Status = r.StatusCode
	hash := sha256.New()
	row.Length, err = io.CopyN(hash, r.Body, half)
	if err == nil {
		fmt.Println("half", p.host)
		var n int64
		n, err = io.Copy(hash, r.Body)
		row.Length += n
	}
	row.Hash = fmt.Sprintf("%x", hash.Sum(nil))
	// Preserve the evidence format for truncated Content-Length responses.
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return errors.New("IncompleteRead")
	}
	return err
}

func (p *drainPeer) upload(row *transferResult, finish <-chan struct{}) error {
	body := make([]byte, half)
	for i := range body {
		body[i] = 255 - byte(i)
	}
	// Expect would add an automatic 100 before the server reads the first half.
	if _, err := fmt.Fprintf(p, "POST /upload HTTP/1.1\r\nHost: %s\r\nContent-Length: %d\r\n\r\n", p.addr, 2*half); err != nil {
		return err
	}
	if _, err := p.Write(body); err != nil {
		return err
	}
	for i := range 2 {
		ack, err := http.ReadResponse(p.reader, nil)
		if err != nil {
			return err
		}
		ack.Body.Close()
		if ack.StatusCode != http.StatusContinue {
			return fmt.Errorf("expected 100 Continue, got %s", ack.Status)
		}
		if i == 0 {
			fmt.Println("half", p.host)
		}
	}
	select {
	case <-finish:
	case <-time.After(250 * time.Second):
		return errors.New("timed out waiting for finish")
	}
	if _, err := p.Write(body); err != nil {
		return err
	}
	r, err := http.ReadResponse(p.reader, nil)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	row.Status = r.StatusCode
	receipt, err := io.ReadAll(r.Body)
	if err != nil {
		return err
	}
	fields := []any{&row.Length, &row.Hash, &row.Signal}
	return json.Unmarshal(receipt, &fields)
}
