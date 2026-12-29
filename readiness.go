package main

import (
	"errors"
	"flag"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
)

type readiness struct {
	path    string
	timeout time.Duration
}

var localPath = regexp.MustCompile("^/[a-zA-Z0-9_./~-]*$")

func (p *readiness) flags(f *flag.FlagSet) {
	f.DurationVar(&p.timeout, "timeout", 15*time.Second, "readiness deadline (100ms to 10m)")
	f.Func("http", "HTTP path on 127.0.0.1 requiring 2xx", func(path string) error {
		if path == "" {
			return errors.New("HTTP path must not be empty")
		}
		p.path = path
		return nil
	})
}

func (p readiness) validate() error {
	if p.timeout < 100*time.Millisecond || p.timeout > 10*time.Minute {
		return errors.New("--timeout must be between 100ms and 10m")
	}
	if p.path != "" && (!localPath.MatchString(p.path) || strings.HasPrefix(p.path, "//") || len(p.path) > 1024) {
		return errors.New("--http requires a simple path such as /health, without a host or query")
	}
	return nil
}

// Use a fresh connection on every attempt. Never consult proxy settings,
// follow a redirect, send credentials or include response bodies in output.
func checkHTTP(port int, path string, budget time.Duration) int {
	if budget <= 0 {
		return 0
	}
	client := http.Client{
		Transport:     &http.Transport{DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: 32 << 10},
		Timeout:       min(budget, time.Second),
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	res, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d%s", port, path))
	if err != nil {
		return 0
	}
	res.Body.Close()
	return res.StatusCode
}

func (p readiness) wait(inspect func(time.Time) (report, error)) (report, error) {
	deadline := time.Now().Add(p.timeout)
	var r report
	var id string
	var status int
	for time.Now().Before(deadline) {
		next, err := inspect(deadline)
		if err != nil {
			return r, err
		}
		r = next
		switch {
		case r.Error != "":
			return r, errors.New(r.Error)
		case r.ID == "" || (id != "" && r.ID != id):
			return r, errors.New("run ID changed")
		case r.Port == 0:
			return r, errors.New("job has no declared TCP port")
		case r.Active <= 0:
			return r, fmt.Errorf("command exited before readiness on TCP port %d", r.Port)
		case r.PortState == "foreign":
			return r, fmt.Errorf("another process holds TCP port %d", r.Port)
		}
		id = r.ID
		if r.PortState == "owned" {
			if p.path == "" {
				if time.Now().Before(deadline) {
					return r, nil
				}
				break
			}
			status = checkHTTP(r.Port, p.path, time.Until(deadline))
			if status/100 == 2 && time.Now().Before(deadline) {
				// A listener can be replaced while the request is in flight.
				after, err := inspect(deadline)
				if err != nil {
					return r, err
				}
				if after.Error != "" {
					return after, errors.New(after.Error)
				}
				if after.ID != id || after.Port != r.Port || after.Active <= 0 || after.PortState != "owned" {
					return after, errors.New("job or TCP ownership changed during HTTP check")
				}
				if time.Now().Before(deadline) {
					after.HTTPStatus = status
					return after, nil
				}
				break
			}
		}
		time.Sleep(min(100*time.Millisecond, time.Until(deadline)))
	}
	if p.path != "" && r.PortState == "owned" {
		if status != 0 {
			return r, fmt.Errorf("HTTP readiness timed out after %s (last status %d)", p.timeout, status)
		}
		return r, fmt.Errorf("HTTP readiness timed out after %s", p.timeout)
	}
	return r, fmt.Errorf("job did not own TCP port %d within %s", r.Port, p.timeout)
}
