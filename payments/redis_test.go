package main

import (
	"bufio"
	"reflect"
	"strings"
	"testing"
)

func TestStreamReplies(t *testing.T) {
	// A timeout and an empty array are different replies. Keep the reader on the next frame.
	r := bufio.NewReader(strings.NewReader("*3\r\n:2\r\n$4\r\n17-0\r\n$4\r\n23-0\r\n*-1\r\n*0\r\n"))
	for _, want := range []any{[]any{2, "17-0", "23-0"}, nil, []any{}} {
		got, err := readReply(r)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("got %#v, %v, want %#v", got, err, want)
		}
	}
}

func TestBinding(t *testing.T) {
	const valid = "redis://tenkai:a%40b%2Bc@db:6379/0"
	if password, ok := binding(valid, "db"); !ok || password != "a@b+c" {
		t.Fatal("expected decoded credentials")
	}
	for _, part := range []string{"redis", "tenkai", "db", "6379", "/0"} {
		if _, ok := binding(strings.Replace(valid, part, part+"1", 1), "db"); ok {
			t.Errorf("accepted incorrect %s", part)
		}
	}
}
