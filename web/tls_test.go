package main

import (
	"bufio"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func TestVisitorBeforeTLS(t *testing.T) {
	const signature = "\r\n\r\n\x00\r\nQUIT\n"
	const ipv4 = signature + "\x21\x11\x00\x10\xc0\x00\x02\x07\xcb\x00\x71\x09\x04\xd2\x20\xfc\x04\x00\x01\x00"
	ipv6 := signature + "\x21\x21\x00\x24" + strings.Repeat("\x00", 36)
	const hello = "\x16\x03\x01"
	for _, tc := range []struct {
		header string
		custom bool
		want   string
	}{
		{"", false, "none"}, {ipv4, false, "192.0.2.7"}, {ipv4, true, "192.0.2.7"},
		{ipv6, true, "other"}, {ipv6, false, ""}, {signature + "\x21\x11\x00\x04abcd", false, ""},
	} {
		r := bufio.NewReader(iotest.OneByteReader(strings.NewReader(tc.header + hello)))
		got, err := readVisitor(r, tc.custom)
		if tc.want == "" {
			if err == nil {
				t.Errorf("accepted unsupported header %x", tc.header)
			}
			continue
		}
		rest, _ := io.ReadAll(r)
		if err != nil || got != tc.want || string(rest) != hello {
			t.Errorf("want %q then ClientHello, got %q then %x: %v", tc.want, got, rest, err)
		}
	}
}
