package main

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestReadinessOptions(t *testing.T) {
	for _, path := range []string{"//example.org", "https://example.org/", "/foo?secret", "/a#fragment", "/a b", "/a\\b", "/%2F", strings.Repeat("/", 1025)} {
		if (readiness{path, time.Second}).validate() == nil {
			t.Errorf("accepted %q", path)
		}
	}
	for _, d := range []time.Duration{0, -1, 99 * time.Millisecond, 11 * time.Minute} {
		if (readiness{"/ok", d}).validate() == nil {
			t.Errorf("accepted %s", d)
		}
	}
	for _, path := range []string{"", "/", "/health/live-v1.2"} {
		if err := (readiness{path, time.Second}).validate(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestHTTPRechecksOwnerAndIgnoresProxy(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/ready" || r.Method != "GET" {
			t.Error("wrong request")
		}
		w.WriteHeader(200)
	}))
	defer server.Close()
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	port, err := strconv.Atoi(strings.TrimPrefix(server.URL, "http://127.0.0.1:"))
	if err != nil {
		t.Fatal(err)
	}
	p := readiness{"/ready", 2 * time.Second}
	for _, change := range []string{"foreign", "id", "exit", "ok"} {
		n := 0
		r, err := p.wait(func(time.Time) (report, error) {
			n++
			r := report{ID: "initial", Port: port, PortState: "owned", Active: 1}
			if n == 2 {
				switch change {
				case "foreign":
					r.PortState = "foreign"
				case "id":
					r.ID = "replacement"
				case "exit":
					r.Active = 0
				}
			}
			return r, nil
		})
		if n != 2 || (err == nil) != (change == "ok") || (r.HTTPStatus == 200) != (change == "ok") {
			t.Fatalf("%s: %+v %v", change, r, err)
		}
	}
	if calls.Load() != 4 {
		t.Fatal("unexpected HTTP request count")
	}
}
