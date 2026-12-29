package main

import (
	"golang.org/x/sys/unix"
	"testing"
)

func TestLinuxPIDRange(t *testing.T) {
	for _, field := range []string{"", "0", "-1", "2147483648", "4294967296", "18446744073709551616", "7abc"} {
		if _, err := parsePID(field); err == nil {
			t.Errorf("accepted %q", field)
		}
	}
	for field, want := range map[string]uint32{"1": 1, "247": 247, "2147483647": 2147483647} {
		if n, err := parsePID(field); err != nil || n != want {
			t.Errorf("parse %q: %d %v", field, n, err)
		}
	}
	if err := signalChildren([]uint32{1 << 31}, unix.SIGTERM, nil); err == nil {
		t.Fatal("out-of-range PID reached pidfd_open")
	}
}
