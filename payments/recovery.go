package main

import (
	"fmt"
	"log"
	"os"
	"reflect"
	"strconv"
	"strings"
)

func (c client) info(section string) map[string]string {
	text, ok := c.call("INFO", section).(string)
	if !ok {
		log.Fatal("cannot read INFO")
	}
	fields := map[string]string{}
	for line := range strings.SplitSeq(text, "\r\n") {
		if key, value, found := strings.Cut(line, ":"); found {
			fields[key] = value
		}
	}
	return fields
}

// The reader survives database restarts. Its exclusive file creation is the payment,
// independent of both Redis persistence and the consumer group's acknowledgement.
func commit(reclaim bool) {
	const path = "/tmp/invoice-17"
	// A failed recovery must not create the evidence a later attempt will read.
	if reclaim {
		data, err := os.ReadFile(path)
		if err != nil || string(data) != "paid" {
			log.Fatal("incomplete payment")
		}
		return
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		log.Fatal("cannot create payment")
	}
	_, err = f.WriteString("paid")
	if f.Close() != nil || err != nil {
		log.Fatal("payment failed")
	}
}

var invoice = []any{"17-0", []any{"invoice", "17"}}

func (c client) recovery(engine, usage, phase string) {
	if phase == "version" {
		version := c.info("server")[engine+"_version"]
		if version == "" {
			log.Fatal("missing server version")
		}
		fmt.Println(version)
		return
	}
	c.expect(denied("NOPERM"), "ACL", "LIST")
	persistence := c.info("persistence")
	memory := c.info("memory")
	aof, policy := "0", "noeviction"
	if usage == "durable" {
		aof = "1"
	} else if usage == "cache" {
		policy = "allkeys-lfu"
	}
	if persistence["aof_enabled"] != aof || memory["maxmemory_policy"] != policy {
		log.Fatal("unexpected persistence or eviction policy")
	}
	switch phase {
	case "write":
		c.expect("OK", "SET", "session", "alice", "EX", "1800")
		expiry := c.call("PEXPIRETIME", "session").(int)
		if expiry <= 0 {
			log.Fatal("session has no expiry")
		}
		c.expect("OK", "XGROUP", "CREATE", "orders", "billing", "0", "MKSTREAM")
		c.expect("17-0", "XADD", "orders", "17-0", "invoice", "17")
		c.expect([]any{[]any{"orders", []any{invoice}}}, "XREADGROUP", "GROUP", "billing", "old", "STREAMS", "orders", ">")
		commit(false)
		if engine == "redis" {
			c.expect("OK", "JSON.SET", "doc", "$", `{"n":17}`)
			c.expect("[17]", "JSON.GET", "doc", "$.n")
		}
		if usage == "durable" {
			c.syncAOF()
		}
		c.expect(expiry, "PEXPIRETIME", "session")
		fmt.Println(expiry)
		return
	case "snapshot":
		if persistence["rdb_changes_since_last_save"] == "0" && persistence["rdb_last_bgsave_status"] == "ok" {
			fmt.Println("saved")
		} else {
			fmt.Println("waiting")
		}
		return
	}
	kind, stamp, hasPrefix := strings.Cut(phase, ":")
	if !hasPrefix {
		kind, stamp = "reclaim", phase
	} else if kind != "resume" && kind != "resize" && kind != "crash" {
		log.Fatal("unknown phase")
	}
	stamp, size, hasSize := strings.Cut(stamp, ":")
	expiry, err := strconv.Atoi(stamp)
	if err != nil || expiry <= 0 || hasSize != (kind == "resize") {
		log.Fatal("invalid phase")
	}
	if usage == "cache" {
		c.expect(0, "DBSIZE")
		c.expect("OK", "SET", "after", "restart")
		fmt.Println("empty")
		return
	}
	c.expect("alice", "GET", "session")
	c.expect(expiry, "PEXPIRETIME", "session")
	if engine == "redis" && kind != "resume" {
		c.expect("[17]", "JSON.GET", "doc", "$.n")
	}
	c.expect([]any{invoice}, "XRANGE", "orders", "-", "+")
	if kind == "resume" || kind == "resize" {
		if c.pending()[0] != 0 {
			log.Fatal("acknowledgement lost")
		}
		c.expect(nil, "XREADGROUP", "GROUP", "billing", "next", "STREAMS", "orders", ">")
		if kind == "resume" {
			fmt.Println("acknowledged")
			return
		}
		limit := map[string]string{"medium": "402653184", "small": "201326592"}[size]
		if limit == "" || memory["maxmemory"] != limit {
			log.Fatal("unexpected memory limit")
		}
		count := c.call("INCR", "resizes").(int)
		c.syncAOF()
		fmt.Println(count)
		return
	}
	if !reflect.DeepEqual(c.pending(), []any{1, "17-0", "17-0"}) {
		log.Fatal("expected pending invoice")
	}
	if kind == "crash" {
		fmt.Println("pending")
		return
	}
	c.expect(nil, "XREADGROUP", "GROUP", "billing", "new", "STREAMS", "orders", ">")
	claim, ok := c.call("XAUTOCLAIM", "orders", "billing", "new", "0", "0-0").([]any)
	if !ok || len(claim) < 2 || !reflect.DeepEqual(claim[1], []any{invoice}) {
		log.Fatal("expected one reclaimed invoice")
	}
	commit(true)
	c.expect(1, "XACK", "orders", "billing", "17-0")
	if usage == "durable" {
		c.syncAOF()
	}
	if c.pending()[0] != 0 {
		log.Fatal("invoice still pending")
	}
	fmt.Println("reclaimed, already paid")
}
