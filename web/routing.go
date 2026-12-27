package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

func runRouting(args []string) {
	host, err := os.Hostname()
	if err != nil {
		log.Fatal(err)
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	switch {
	case len(args) == 2 && args[0] == "loopback":
		// Only print the synthetic canaries whose digest the redaction scenario supplied.
		token, key := os.Getenv("API_TOKEN"), os.Getenv("SIGNING_KEY")
		lines := strings.Split(key, "\n")
		if token == "" || len(lines) != 3 || fmt.Sprintf("%x", sha256.Sum256([]byte(token+"\n"+key))) != args[1] {
			log.Fatal("the Variables did not arrive")
		}
		listener, err := net.Listen("tcp", "127.0.0.1:8080")
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("starting\n%s\nAPI_TOKEN=%s\n%s\nlistening on loopback\n%s\n", token, token, key, lines[1])
		log.Fatal(http.Serve(listener, index("ok")))
	case len(args) == 1 && args[0] == "traffic":
		serve("8080", traffic(host))
	case len(args) == 1 && args[0] == "private":
		handler := private(host)
		go serve("8081", handler)
		go serve("8082", handler)
		serve("80", handler)
	case len(args) == 1 && args[0] == "compression":
		serve(port, func(w http.ResponseWriter, r *http.Request) {
			plainOrStream(w, r, "/events")
			if r.RequestURI == "/task" {
				io.WriteString(w, host)
				return
			}
			w.Header().Set("Content-Length", strconv.Itoa(len(padding)))
			io.WriteString(w, padding)
		})
	case len(args) == 2 && args[0] == "host":
		serve(port, func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprintf(w, "%s %s", args[1], r.Host)
		})
	case len(args) == 1 && (args[0] == "tcp" || args[0] == "tcp-identify"):
		go tcp("2222", func(c net.Conn) {
			fmt.Fprintln(c, "tenkai-tcp", host)
			io.Copy(c, c)
		})
		body := "ok"
		if args[0] == "tcp-identify" {
			body = "Hostname: " + host
		}
		serve(port, func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, body) })
	case len(args) == 2 && (args[0] == "internal" || args[0] == "internal-broken"):
		if args[0] == "internal" {
			go serve("8080", index(args[1]))
		}
		tcp("9000", func(c net.Conn) {
			if _, err := fmt.Fprintln(c, args[1]); err != nil {
				return
			}
			// Only short probes signal completion. EOF can be a half-close from a holder.
			until := time.Now().Add(time.Hour)
			c.SetReadDeadline(until)
			var signal [len("done\n")]byte
			if _, err := io.ReadFull(c, signal[:]); err == io.EOF {
				time.Sleep(time.Until(until))
			}
		})
	case len(args) == 2 && args[0] == "internal-probe":
		probeInternal(args[1])
	case len(args) == 2 && args[0] == "internal-hold":
		holdInternal(args[1])
	case len(args) == 2 && args[0] == "internal-once":
		fmt.Println(internalVersion(args[1], 2*time.Second))
	case len(args) == 3 && args[0] == "replica-probe":
		probeReplica(args[1], args[2])
	case len(args) == 1 && args[0] == "replica":
		go serve("8080", index("ok"))
		tcp("9000", func(c net.Conn) {
			line, err := bufio.NewReader(c).ReadString('\n')
			if err == nil || err == io.EOF {
				fmt.Fprintln(c, "pong:"+strings.TrimSuffix(line, "\n"))
			}
		})
	default:
		log.Fatal("usage: web routing loopback DIGEST|traffic|private|compression|host NAME|tcp|tcp-identify|internal VERSION|internal-broken VERSION|internal-probe HOST|internal-hold HOST|internal-once HOST|replica|replica-probe VIP:PORT DURATION")
	}
}

func serve(port string, handler http.HandlerFunc) {
	log.Fatal(http.ListenAndServe(":"+port, handler))
}

func tcp(port string, handle func(net.Conn)) {
	listener, err := net.Listen("tcp", ":"+port)
	if err != nil {
		log.Fatal(err)
	}
	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Fatal(err)
		}
		go func() {
			defer conn.Close()
			handle(conn)
		}()
	}
}

func index(version string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/index.html" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintln(w, version)
	}
}

var padding = strings.Repeat("x", 4096)

func plainOrStream(w http.ResponseWriter, r *http.Request, stream string) {
	w.Header().Set("Content-Type", "text/plain")
	if r.RequestURI == stream {
		w.Header().Set("Content-Type", "text/event-stream")
	}
}

func traffic(host string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		first := func(name string) string {
			if values := r.Header.Values(name); len(values) > 0 {
				return values[0]
			}
			return "-"
		}
		prefixes := r.Header.Values("X-Forwarded-Prefix")
		if len(prefixes) == 0 {
			prefixes = []string{"-"}
		}
		var limits [14]string
		for i := range limits {
			limits[i] = first("X-Limit-" + strconv.Itoa(i))
		}
		h := w.Header()
		h.Set("X-Observed", strings.Join([]string{r.RequestURI, first("X-Shop"), first("X-Drop"), strings.Join(prefixes, ",")}, "|"))
		h.Set("X-Observed-Limits", strings.Join(limits[:], ","))
		h.Set("X-Shop", "backend")
		h.Set("X-Remove", "backend")
		plainOrStream(w, r, "/stream")
		body := strings.Join([]string{host, first("X-Real-IP"), first("X-Forwarded-For"), padding}, " ")
		h.Set("Content-Length", strconv.Itoa(len(body)))
		io.WriteString(w, body)
	}
}

func private(host string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		port := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr).Port
		remote, _, _ := net.SplitHostPort(r.RemoteAddr)
		if r.RequestURI == "/ready" {
			visibility := "public"
			if r.Header.Values("X-Check") != nil {
				visibility = "private"
			}
			fmt.Println("probe", port, visibility)
		}
		// The caller adds a newline between JSON documents from different listeners.
		body, _ := json.Marshal(map[string]any{"hostname": host, "remoteAddr": remote, "port": port})
		w.Write(body)
	}
}
