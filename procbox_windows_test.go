package main

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPortState(t *testing.T) {
	for _, c := range []struct {
		owners []uint32
		want   string
	}{
		{nil, "free"}, {[]uint32{12}, "owned"}, {[]uint32{12, 12}, "owned"},
		{[]uint32{12, 27}, "foreign"}, {[]uint32{0}, "unknown"},
	} {
		if got := classify([]uint32{12}, c.owners); got != c.want {
			t.Fatalf("%v: got %s, want %s", c.owners, got, c.want)
		}
	}
}
func TestBoundPort(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:0", "[::1]:0"} {
		t.Run(addr, func(t *testing.T) {
			l, err := net.Listen("tcp", addr)
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			pids, err := owners(l.Addr().(*net.TCPAddr).Port)
			if err != nil {
				t.Fatal(err)
			}
			if classify([]uint32{uint32(os.Getpid())}, pids) != "owned" {
				t.Fatalf("listener PIDs: %v", pids)
			}
		})
	}
}
func TestLogLimit(t *testing.T) {
	var b tail
	b.Write([]byte(strings.Repeat("A", maxLog)))
	b.Write([]byte("end"))
	if len(b.String()) != maxLog || !strings.HasSuffix(b.String(), "end") {
		t.Fatal("tail failed")
	}
}
func TestBatchCommand(t *testing.T) {
	path := filepath.Join(t.TempDir(), "example.cmd")
	if err := os.WriteFile(path, []byte("@echo off"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, arg := range []string{"&other", "%PATH%", "line\nbreak", "x\"y"} {
		if _, _, err := command([]string{path, arg}); err == nil {
			t.Fatalf("accepted %q", arg)
		}
	}
}
func TestInvalidNames(t *testing.T) {
	for _, s := range []string{"", "../web", "web\\test", "x*", "a b", "A", "-n", strings.Repeat("a", 49)} {
		if validName.MatchString(s) {
			t.Fatalf("accepted %q", s)
		}
	}
}
