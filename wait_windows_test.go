package main

import (
	"strings"
	"testing"
	"time"
)

func TestLastLines(t *testing.T) {
	for _, c := range []struct {
		log  string
		n    int
		want string
	}{
		{"", 1, ""}, {"partial", 1, "partial"}, {"x\ny\n", 1, "y\n"},
		{"x\r\ny\r\n", 1, "y\r\n"}, {"x\n\n", 1, "\n"}, {"x\n\n", 2, "x\n\n"},
		{"x\nα\nβ", 2, "α\nβ"}, {"x\n", 9, "x\n"}, {"x", 0, ""},
		{strings.Repeat("\n", maxLog), 1, "\n"},
	} {
		if got := lastLines(c.log, c.n); got != c.want {
			t.Errorf("tail(%d) got %q want %q", c.n, got, c.want)
		}
	}
}

func TestWaitPinsFirstRun(t *testing.T) {
	probe := readiness{timeout: time.Second}
	calls := 0
	_, err := probe.wait(func(time.Time) (report, error) {
		calls++
		if calls == 1 {
			return report{ID: "first", Active: 1, Port: 43173, PortState: "free"}, nil
		}
		return report{ID: "replacement", Active: 1, Port: 43173, PortState: "owned"}, nil
	})
	if err == nil || err.Error() != "run ID changed" || calls != 2 {
		t.Fatalf("calls %d, err %v", calls, err)
	}
}
