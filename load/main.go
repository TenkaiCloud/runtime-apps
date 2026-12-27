//go:build linux

package main

import (
	"io"
	"log"
	"net/http"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"syscall"
	"time"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: load shop|telemetry|build|cpu|memory")
	}
	switch os.Args[1] {
	case "cpu":
		for {
			burn(time.Minute)
		}
	case "memory":
		// Let the Worker become active before exceeding its 256 MiB limit.
		time.Sleep(time.Minute)
		allocate(400)
		log.Fatal("expected the kernel to kill this worker")
	case "shop":
		log.Fatal(http.ListenAndServe(":8080", http.HandlerFunc(shop)))
	case "telemetry":
		log.Fatal(http.ListenAndServe(":8080", http.HandlerFunc(telemetry)))
	case "build":
		version := os.Getenv("VERSION")
		if version == "" {
			log.Fatal("missing build VERSION")
		}
		log.Fatal(http.ListenAndServe(":8080", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Connection", "close")
			w.Header().Set("Content-Length", strconv.Itoa(len(version)))
			io.WriteString(w, version)
			// The peer checks which release took the request before watching autoscaling.
			if r.URL.Path == "/burn" && http.NewResponseController(w).Flush() == nil {
				burn(120 * time.Second)
			}
		})))
	default:
		log.Fatal("expected shop, telemetry, build, cpu or memory")
	}
}

func shop(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/work" {
		io.WriteString(w, "shop")
		return
	}
	// A CPU quota stretches wall time. Charge one CPU second to this request only.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for end := threadCPU() + time.Second; threadCPU() < end; {
	}
	io.WriteString(w, "worked")
}

func threadCPU() time.Duration {
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_THREAD, &usage); err != nil {
		log.Fatal(err)
	}
	return time.Duration(usage.Utime.Nano() + usage.Stime.Nano())
}

func telemetry(w http.ResponseWriter, r *http.Request) {
	status := http.StatusOK
	switch r.URL.Path {
	case "/slow":
		time.Sleep(300 * time.Millisecond)
		status = http.StatusServiceUnavailable
	case "/memory":
		status = http.StatusRequestEntityTooLarge
	case "/mode":
		if os.Getenv("MODE") == "applied" {
			status = http.StatusCreated
		}
	case "/events":
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	}
	// The client must receive the response before the workload starts or the kernel kills us.
	// A reused connection would stall its next request until the burn ends.
	w.Header().Set("Connection", "close")
	w.Header().Set("Content-Length", "2")
	w.WriteHeader(status)
	io.WriteString(w, "ok")
	if err := http.NewResponseController(w).Flush(); err != nil {
		return
	}
	switch r.URL.Path {
	case "/peak":
		pressure := allocate(128)
		burn(12 * time.Second)
		runtime.KeepAlive(pressure)
		// The minute after the burst must measure idle memory, not the Go heap cache.
		debug.FreeOSMemory()
	case "/burn":
		burn(180 * time.Second)
	case "/memory":
		time.Sleep(time.Second)
		allocate(400)
	}
}

func allocate(mib int) []byte {
	// Untouched virtual pages do not count against the container's memory limit.
	pages := make([]byte, mib<<20)
	for i := 0; i < len(pages); i += os.Getpagesize() {
		pages[i] = 1
	}
	return pages
}

func burn(duration time.Duration) {
	for end := time.Now().Add(duration); time.Now().Before(end); {
	}
}
