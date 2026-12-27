package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/signal"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func main() {
	log.SetFlags(0)
	args := os.Args[1:]
	if len(args) == 1 && args[0] == "serve" {
		// The reader stays ready during database outages. Never expose its payment file.
		s := http.Server{Addr: ":8080", ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})}
		log.Fatal(s.ListenAndServe())
	}
	if len(args) == 1 && args[0] == "fill-cache" {
		c := connect("127.0.0.1", false)
		defer c.Close()
		c.fillCache()
		return
	}
	if len(args) != 4 || (args[0] != "redis" && args[0] != "valkey") || (args[1] != "durable" && args[1] != "snapshots" && args[1] != "cache") {
		log.Fatal("usage: payments serve | payments fill-cache | payments ENGINE USAGE HOST PHASE")
	}
	engine, usage, host, phase := args[0], args[1], args[2], args[3]
	c := connect(host, strings.HasPrefix(phase, "crash:"))
	defer c.Close()
	switch phase {
	case "consume":
		c.consume()
	case "before":
		json.NewEncoder(os.Stdout).Encode(c.pending())
	case "after":
		starts := c.call("GET", "starts")
		paid := c.call("GET", "paid")
		// Reading new orders changes the pending list. Capture it first.
		pending := c.pending()
		unread := c.call("XREADGROUP", "GROUP", "billing", "next", "STREAMS", "orders", ">")
		json.NewEncoder(os.Stdout).Encode(map[string]any{"starts": starts, "paid": paid, "pending": pending, "unread": unread})
	default:
		c.recovery(engine, usage, phase)
	}
}

func (c client) fillCache() {
	c.expect("OK", "SET", "hot", "1")
	reads, writes := 0, 0
	for range 50 {
		c.expect("1", "GET", "hot")
		reads++
	}
	value := strings.Repeat("0", 1024)
	for i := range 400_000 {
		c.expect("OK", "SET", "key:"+strconv.Itoa(i), value)
		writes++
	}
	json.NewEncoder(os.Stdout).Encode(map[string]int{"reads": reads, "writes": writes})
}

func (c client) pending() []any {
	p, ok := c.call("XPENDING", "orders", "billing").([]any)
	if !ok || len(p) < 3 {
		log.Fatal("invalid XPENDING reply")
	}
	return p[:3]
}

func (c client) syncAOF() {
	c.expect([]any{1, 0}, "WAITAOF", "1", "0", "4000")
}

func (c client) consume() {
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM)
	defer signal.Stop(stop)
	starts, ok := c.call("INCR", "starts").(int)
	if !ok || starts < 1 {
		log.Fatal("invalid starts counter")
	}
	if starts != 1 {
		<-stop
		return
	}
	c.expect("OK", "XGROUP", "CREATE", "orders", "billing", "0", "MKSTREAM")
	for _, amount := range []string{"17", "23", "31"} {
		id := amount + "-0"
		c.expect(id, "XADD", "orders", id, "amount", amount)
	}
	batch := c.call("XREADGROUP", "GROUP", "billing", "first", "COUNT", "2", "STREAMS", "orders", ">")
	want := []any{[]any{"17-0", []any{"amount", "17"}}, []any{"23-0", []any{"amount", "23"}}}
	if !reflect.DeepEqual(batch, []any{[]any{"orders", want}}) {
		log.Fatal("expected orders 17 and 23")
	}
	first := batch.([]any)[0].([]any)[1].([]any)[0].([]any)
	amount := first[1].([]any)[1].(string)
	<-stop
	// Finish only the first delivery on the original connection. No reconnect or retry.
	c.expect(17, "INCRBY", "paid", amount)
	c.expect(1, "XACK", "orders", "billing", first[0].(string))
	c.syncAOF()
}
