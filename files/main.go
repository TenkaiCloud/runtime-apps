package main

import (
	"crypto/rand"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

func main() {
	args := os.Args[1:]
	switch {
	case len(args) == 2 && args[0] == "wiki":
		serveWiki(args[1])
	case len(args) == 2 && args[0] == "volume":
		volumeWriter(args[1])
	case len(args) == 2 && args[0] == "first-read":
		firstRead(args[1])
	case len(args) == 2 && args[0] == "migrate":
		migrate(args[1])
	case len(args) == 1 && args[0] == "seed":
		// Keep the first restore observable while the second volume still holds the candidate's note.
		for i := 1; i <= 20000; i++ {
			if err := os.WriteFile(fmt.Sprintf("/data/%d", i), []byte("data\n"), 0644); err != nil {
				log.Fatal(err)
			}
		}
		if err := os.WriteFile("/extra/note", []byte("first\n"), 0644); err != nil {
			log.Fatal(err)
		}
	case len(args) == 1 && args[0] == "candidate":
		if err := os.WriteFile("/extra/note", []byte("candidate\n"), 0644); err != nil {
			log.Fatal(err)
		}
		listen("9999")
	case len(args) > 0 && args[0] == "serve":
		serve(args[1:])
	case len(args) == 1 && (args[0] == "start" || args[0] == "starts"):
		id, err := os.ReadFile("/proc/sys/kernel/random/uuid")
		if err != nil {
			log.Fatal(err)
		}
		if args[0] == "starts" {
			appendSync("/tmp/starts", string(id))
		} else if err := os.WriteFile("/tmp/start", id, 0644); err != nil {
			log.Fatal(err)
		}
		for _, name := range []string{args[0], "marker"} {
			http.HandleFunc("GET /"+name, func(w http.ResponseWriter, r *http.Request) {
				http.ServeFile(w, r, "/tmp/"+name)
			})
		}
		listen("8080")
	case len(args) == 2 && args[0] == "writer":
		// Even a stale writer killed before readiness must leave evidence.
		appendSync("/tmp/writes", args[1])
		go func() {
			for range time.Tick(250 * time.Millisecond) {
				appendSync("/tmp/writes", args[1])
			}
		}()
		http.HandleFunc("GET /writes", func(w http.ResponseWriter, r *http.Request) {
			http.ServeFile(w, r, "/tmp/writes")
		})
		listen("8080")
	case len(args) == 1 && args[0] == "journal":
		term := make(chan os.Signal, 1)
		signal.Notify(term, syscall.SIGTERM)
		var id [16]byte
		rand.Read(id[:])
		suffix := fmt.Sprintf(" %x\n", id)
		appendSync("/tmp/events", "start"+suffix)
		<-term
		// A copy taken before shutdown will miss this last write.
		time.Sleep(4 * time.Second)
		appendSync("/tmp/events", "stop"+suffix)
	default:
		log.Fatal("usage: files serve [flags] | migrate conflict|fail|wait|apply | seed | candidate | start | starts | writer VERSION | journal | wiki replace|append | volume normal|large|blocked|crash | first-read HOST")
	}
}

func migrate(mode string) {
	writeNote := func(value string) {
		if err := os.WriteFile("/data/note", []byte(value+"\n"), 0644); err != nil {
			log.Fatal(err)
		}
	}
	switch mode {
	case "conflict":
		fmt.Fprintln(os.Stderr, "relation already exists")
		os.Exit(3)
	case "fail":
		note, err := os.ReadFile("/data/note")
		if err != nil {
			log.Fatal(err)
		}
		fmt.Print(string(note))
		writeNote("half")
		time.Sleep(15 * time.Second)
		os.Exit(3)
	case "wait":
		fmt.Println("waiting for a lock")
		for {
			writeNote("half")
			time.Sleep(time.Second)
		}
	case "apply":
		writeNote("migrated")
	default:
		log.Fatal("usage: files migrate conflict|fail|wait|apply")
	}
}

func appendSync(path, value string) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND|os.O_SYNC, 0644)
	if err != nil {
		log.Fatal(err)
	}
	if _, err := f.WriteString(value); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
}

func listen(port string) {
	http.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { fmt.Fprintln(w, "ok") })
	log.Fatal(http.ListenAndServe(":"+port, nil))
}

func serve(args []string) {
	port := flag.String("port", "8080", "HTTP port")
	note := flag.String("note", "", "overwrite /data/note at startup")
	container := flag.Bool("container", false, "expose the container hostname")
	upload := flag.Bool("upload", false, "accept uploads")
	writes := flag.Bool("writes", false, "acknowledge durable writes")
	flag.CommandLine.Parse(args)
	http.HandleFunc("GET /note", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "/data/note")
	})
	if *note != "" {
		if err := os.WriteFile("/data/note", []byte(*note+"\n"), 0644); err != nil {
			log.Fatal(err)
		}
	}
	if *container {
		host, err := os.Hostname()
		if err != nil {
			log.Fatal(err)
		}
		http.HandleFunc("GET /container", func(w http.ResponseWriter, r *http.Request) { fmt.Fprintln(w, host) })
	}
	if *upload {
		http.HandleFunc("GET /cgi-bin/upload", func(w http.ResponseWriter, r *http.Request) {
			if err := os.WriteFile("/data/uploaded", []byte("uploaded\n"), 0644); err != nil {
				w.WriteHeader(500)
				return
			}
			fmt.Fprintln(w, "ok")
		})
	}
	if *writes {
		if err := os.MkdirAll("/data/writes", 0755); err != nil {
			log.Fatal(err)
		}
		dir, err := os.Open("/data/writes")
		if err != nil {
			log.Fatal(err)
		}
		defer dir.Close()
		http.HandleFunc("GET /cgi-bin/write", func(w http.ResponseWriter, r *http.Request) {
			name := r.URL.RawQuery
			if !filepath.IsLocal(name) || filepath.Base(name) != name || name == "." {
				w.WriteHeader(400)
				return
			}
			// The marker is empty. Its directory entry is the write the client relies on.
			f, err := os.OpenFile("/data/writes/"+name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
			if err != nil || f.Close() != nil || dir.Sync() != nil {
				w.WriteHeader(500)
				return
			}
			fmt.Fprintln(w, "ok")
		})
	}
	listen(*port)
}
