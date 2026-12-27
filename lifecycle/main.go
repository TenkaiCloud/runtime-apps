package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

func main() {
	log.SetFlags(0)
	switch {
	case len(os.Args) == 2 && os.Args[1] == "console":
		console()
	case len(os.Args) == 2 && os.Args[1] == "logs":
		// Use only synthetic canaries. The test reads the redacted lines through Tenkai.
		for i := 1; i <= 30; i++ {
			fmt.Printf("line %d token %s\n", i, os.Getenv("API_TOKEN"))
			time.Sleep(200 * time.Millisecond)
		}
		fmt.Println("connecting to", os.Getenv("DATABASE_URL"))
		waitForTerm()
	case len(os.Args) == 2 && os.Args[1] == "flood":
		line := strings.Repeat("x", 1000)
		for range 64000 {
			fmt.Println(line)
		}
		fmt.Println("done writing")
		waitForTerm()
	case len(os.Args) == 2 && os.Args[1] == "unreachable":
		fmt.Fprintln(os.Stderr, "cannot reach the queue")
		time.Sleep(5 * time.Second)
		os.Exit(1)
	case len(os.Args) == 2 && os.Args[1] == "stamp":
		switch os.Getenv("STAMP") {
		case "A":
			fmt.Println("A")
			time.Sleep(120 * time.Second)
		case "B":
			fmt.Println("B")
			os.Exit(23)
		default:
			log.Fatal("STAMP must be A or B")
		}
	case len(os.Args) == 2 && os.Args[1] == "worker":
		worker()
	case len(os.Args) == 2 && os.Args[1] == "shutdown":
		shutdown()
	case len(os.Args) == 2 && os.Args[1] == "port":
		listen(os.Getenv("PORT"), func(r *http.Request) string {
			addr := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
			return strconv.Itoa(addr.Port)
		})
	case len(os.Args) >= 3 && os.Args[1] == "start":
		start(os.Args[2:])
	case len(os.Args) == 3 && os.Args[1] == "probe":
		probe(os.Args[2], false)
	case len(os.Args) == 4 && os.Args[1] == "probe" && os.Args[2] == "--status":
		probe(os.Args[3], true)
	default:
		log.Fatal("usage: lifecycle console | logs | flood | unreachable | stamp | worker | shutdown | port | start [--port PORT] SECONDS [JOURNAL] | probe [--status] URL")
	}
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func listen(port string, body func(*http.Request) string) {
	if port == "" {
		log.Fatal("PORT is required")
	}
	check(http.ListenAndServe("0.0.0.0:"+port, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, body(r))
	})))
}

func console() {
	name, err := os.Hostname()
	check(err)
	go listen("8080", func(*http.Request) string { return name })
	fmt.Println("started", name)
	ticks := time.NewTicker(500 * time.Millisecond)
	for range ticks.C {
		for _, action := range []string{"rotate", "after", "exit"} {
			err := os.Remove("/tmp/" + action)
			if os.IsNotExist(err) {
				continue
			}
			check(err)
			if action == "rotate" {
				// Exceed the 10 MiB log limit without rotating any files ourselves.
				line := strings.Repeat("x", 4096)
				for range 3072 {
					fmt.Println(line)
				}
			}
			fmt.Fprintln(os.Stderr, action, name)
			if action == "exit" {
				os.Exit(1)
			}
		}
	}
}

func waitForTerm() {
	term := make(chan os.Signal, 1)
	signal.Notify(term, syscall.SIGTERM)
	<-term
	signal.Stop(term)
}

func worker() {
	name, err := os.Hostname()
	check(err)
	fmt.Println("worker", name)
	waitForTerm()
	const gate = "/tmp/consumer-exit"
	info, err := os.Stat(gate)
	if os.IsNotExist(err) {
		return
	}
	check(err)
	if info.Mode()&os.ModeNamedPipe != 0 {
		check(os.WriteFile(gate+".ready", nil, 0666))
		_, err := os.ReadFile(gate)
		check(err)
	}
}

func shutdown() {
	term := make(chan os.Signal, 1)
	signal.Notify(term, syscall.SIGTERM)
	var stopping atomic.Bool
	go func() {
		<-term
		stopping.Store(true)
	}()
	// Keep answering until killed so a client can observe delivery of SIGTERM.
	listen("8080", func(*http.Request) string {
		if stopping.Load() {
			return "SIGTERM"
		}
		return "ready"
	})
}

func start(args []string) {
	port := os.Getenv("PORT")
	if port == "" {
		port = "3001"
	}
	flags := flag.NewFlagSet("start", flag.ExitOnError)
	flags.StringVar(&port, "port", port, "override PORT")
	flags.Parse(args)
	delay, err := time.ParseDuration(flags.Arg(0) + "s")
	if err != nil || delay < 0 || flags.NArg() > 2 {
		log.Fatal("usage: lifecycle start [--port PORT] SECONDS [JOURNAL]")
	}
	record := func(event string) {
		line := time.Now().UTC().Format("2006-01-02T15:04:05.000Z") + " " + event
		fmt.Println(line)
		if path := flags.Arg(1); path != "" {
			file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0666)
			check(err)
			_, err = fmt.Fprintln(file, line)
			check(err)
			check(file.Close())
		}
	}
	term := make(chan os.Signal, 1)
	signal.Notify(term, syscall.SIGTERM)
	record("start")
	steps := time.NewTicker(5 * time.Second)
	complete := time.After(delay)
	for {
		select {
		case <-steps.C:
			record("step")
		case <-complete:
			steps.Stop()
			record("complete")
			go listen(port, func(*http.Request) string { return "ok" })
		case <-term:
			record("sigterm")
			return
		}
	}
}

func probe(url string, status bool) {
	client := http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return fmt.Errorf("unexpected redirect")
	}}
	response, err := client.Get(url)
	check(err)
	defer response.Body.Close()
	_, err = io.Copy(os.Stdout, response.Body)
	check(err)
	if status {
		fmt.Print(" ", response.StatusCode)
	}
	fmt.Println()
}
