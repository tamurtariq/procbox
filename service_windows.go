package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

type scope struct{ dir, prefix, acl string }

const pipeRoot = "\\\\.\\pipe\\"

var validName = regexp.MustCompile("^[a-z0-9][a-z0-9_-]{0,47}$")

func here() (scope, error) {
	dir, err := os.Getwd()
	if err != nil {
		return scope{}, err
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return scope{}, err
	}
	for p := dir; ; p = filepath.Dir(p) {
		if _, err := os.Stat(filepath.Join(p, ".git")); err == nil {
			dir = p
			break
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return scope{}, err
	}
	sid := user.User.Sid.String()
	hash := sha256.Sum256([]byte(sid + "|" + strings.ToLower(dir)))
	return scope{dir, "procbox-" + hex.EncodeToString(hash[:16]) + "-", "D:P(A;;GA;;;" + sid + ")"}, nil
}

func (s scope) names() ([]string, error) {
	pattern, err := windows.UTF16PtrFromString(pipeRoot + "*")
	if err != nil {
		return nil, err
	}
	var data windows.Win32finddata
	h, err := windows.FindFirstFile(pattern, &data)
	if err != nil {
		return nil, err
	}
	defer windows.FindClose(h)
	var names []string
	for {
		name := windows.UTF16ToString(data.FileName[:])
		if strings.HasPrefix(name, s.prefix) && validName.MatchString(name[len(s.prefix):]) {
			names = append(names, name[len(s.prefix):])
		}
		err = windows.FindNextFile(h, &data)
		if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	sort.Strings(names)
	return names, nil
}

type report struct {
	Name       string   `json:"name"`
	ID         string   `json:"id"`
	Workspace  string   `json:"workspace"`
	Root       uint32   `json:"rootPid"`
	Active     int      `json:"active"`
	PIDs       []uint32 `json:"pids"`
	Port       int      `json:"port"`
	PortState  string   `json:"portState"`
	HTTPStatus int      `json:"httpStatus,omitempty"`
	Listeners  []uint32 `json:"listenerPids,omitempty"`
	Verified   bool     `json:"verified"`
	Forced     bool     `json:"forced,omitempty"`
	Error      string   `json:"error,omitempty"`
	Log        string   `json:"log,omitempty"`
}

type request struct {
	Action, ID string
	Force      bool
}
type service struct {
	base report
	job  *job
}

func (v *service) inspect() report {
	r := v.base
	ids, err := v.job.pids()
	if err != nil {
		r.Active = -1
		r.Error = err.Error()
		return r
	}
	r.Active = len(ids)
	r.PIDs = ids
	if r.Port != 0 {
		r.PortState = "unknown"
		owners, err := owners(r.Port)
		if err != nil {
			r.Error = err.Error()
			return r
		}
		r.Listeners = owners
		r.PortState = classify(ids, owners)
	}
	return r
}

func (v *service) stop(force bool) report {
	j := v.job
	// Send a console break only to the launch's live process group.
	if state, err := windows.WaitForSingleObject(j.root.Process, 0); err == nil && state == uint32(windows.WAIT_TIMEOUT) {
		_ = windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, j.root.ProcessId)
	}
	deadline := time.Now().Add(1250 * time.Millisecond)
	forced := false
	for {
		r := v.inspect()
		r.Forced = forced
		if r.Error != "" {
			return r
		}
		if r.Active == 0 && (r.PortState == "free" || r.PortState == "unchecked") {
			r.Verified = true
			return r
		}
		if time.Now().After(deadline) {
			if r.Active == 0 {
				r.Error = "job exited but TCP port is " + r.PortState
				return r
			}
			if !force || forced {
				r.Error = "job still active; retry with --force for job-only termination"
				return r
			}
			if err := windows.TerminateJobObject(j.handle, 1); err != nil {
				r.Error = err.Error()
				return r
			}
			forced = true
			deadline = time.Now().Add(2 * time.Second)
		}
		time.Sleep(40 * time.Millisecond)
	}
}

func (v *service) answer(c net.Conn) bool {
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	var q request
	if json.NewDecoder(io.LimitReader(c, 1024)).Decode(&q) != nil {
		return false
	}
	r := v.inspect()
	if q.ID != "" && q.ID != r.ID {
		r.Error = "run ID changed"
	} else {
		switch q.Action {
		case "logs":
			r.Log = v.job.logs.String()
		case "status":
		case "stop":
			r = v.stop(q.Force)
		default:
			r.Error = "unknown request"
		}
	}
	json.NewEncoder(c).Encode(r)
	return q.Action == "stop" && r.Active == 0
}

func (s scope) call(name string, q request) (report, error) {
	return s.callUntil(name, q, time.Now().Add(10*time.Second))
}

func (s scope) callUntil(name string, q request, deadline time.Time) (report, error) {
	var r report
	if !validName.MatchString(name) {
		return r, errors.New("invalid service name")
	}
	timeout := min(2*time.Second, time.Until(deadline))
	if timeout <= 0 {
		return r, errors.New("control pipe deadline expired")
	}
	c, err := winio.DialPipe(pipeRoot+s.prefix+name, &timeout)
	if err != nil {
		return r, fmt.Errorf("cannot reach %q in this worktree: %w", name, err)
	}
	defer c.Close()
	if err := c.SetDeadline(time.Now().Add(min(8*time.Second, time.Until(deadline)))); err != nil {
		return r, err
	}
	if err = json.NewEncoder(c).Encode(q); err != nil {
		return r, err
	}
	err = json.NewDecoder(io.LimitReader(c, 2<<20)).Decode(&r)
	return r, err
}

func (s scope) run(name string, port int, args []string, background bool, probe readiness) (int, error) {
	if !validName.MatchString(name) {
		return 1, errors.New("use a lowercase name of 1-48 letters, digits, underscores or dashes, starting with a letter or digit")
	}
	if port < 0 || port > 65535 {
		return 1, errors.New("invalid port")
	}
	if port != 0 {
		pids, err := owners(port)
		if err != nil {
			return 1, fmt.Errorf("inspect local TCP listeners: %w", err)
		}
		if len(pids) > 0 {
			return 1, fmt.Errorf("port %d already in use; refusing launch", port)
		}
	}
	ln, err := winio.ListenPipe(pipeRoot+s.prefix+name, &winio.PipeConfig{SecurityDescriptor: s.acl})
	if err != nil {
		return 1, fmt.Errorf("cannot reserve %q (already running?): %w", name, err)
	}
	defer ln.Close()
	id := make([]byte, 12)
	if _, err = rand.Read(id); err != nil {
		return 1, err
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt)
	defer signal.Stop(signals)
	j, err := launch(args)
	if err != nil {
		return 1, err
	}
	defer j.close()
	v := service{report{Name: name, ID: hex.EncodeToString(id), Workspace: s.dir, Port: port, PortState: "unchecked", Root: j.root.ProcessId}, j}
	if background {
		if err := v.ready(probe); err != nil {
			return 1, err
		}
	} else {
		fmt.Fprintf(os.Stderr, "Supervising %s (%s) in %s. Use procbox logs %s for output.\n", name, v.base.ID, s.dir, name)
	}
	incoming := make(chan net.Conn)
	ended := make(chan struct{})
	defer close(ended)
	go func() {
		defer close(incoming)
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			select {
			case incoming <- c:
			case <-ended:
				c.Close()
				return
			}
		}
	}()
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case c := <-incoming:
			if c == nil {
				return 1, errors.New("control pipe closed")
			}
			if v.answer(c) {
				return 0, nil
			}
		case <-signals:
			r := v.stop(true)
			if !r.Verified {
				return 2, errors.New(r.Error)
			}
			return 0, nil
		case <-ticker.C:
			ids, err := j.pids()
			if err != nil {
				return 1, err
			}
			if len(ids) == 0 {
				var code uint32
				if err := windows.GetExitCodeProcess(j.root.Process, &code); err != nil {
					return 1, err
				}
				if code != 0 {
					fmt.Fprint(os.Stderr, j.logs.String())
				}
				return int(code), nil
			}
		}
	}
}
