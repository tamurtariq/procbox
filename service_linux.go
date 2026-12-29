package main

import (
	"bufio"
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"os"
	"sort"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

var stopSignals = []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP}

func supervisorAttrs() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true} }
func abortSupervisor(p *os.Process)         { _ = p.Signal(syscall.SIGTERM) }
func linked(info os.FileInfo) bool          { return info.Mode()&os.ModeSymlink != 0 }

func platformScope(dir string) (scope, error) {
	digest := sha256.Sum256([]byte(fmt.Sprintf("%d|%s", os.Geteuid(), dir)))
	return scope{dir: dir, prefix: fmt.Sprintf("@procbox-%x-", digest[:16])}, nil
}

// Linux abstract sockets disappear with their last descriptor. Authenticate
// both ends because the abstract namespace has no filesystem permissions.
func sameUser(c *net.UnixConn) bool {
	raw, err := c.SyscallConn()
	if err != nil {
		return false
	}
	ok := false
	err = raw.Control(func(fd uintptr) {
		cred, err := unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
		ok = err == nil && cred.Uid == uint32(os.Geteuid())
	})
	return err == nil && ok
}

type localListener struct{ *net.UnixListener }

func (l localListener) Accept() (net.Conn, error) {
	for {
		c, err := l.AcceptUnix()
		if err != nil {
			return nil, err
		}
		if sameUser(c) {
			return c, nil
		}
		c.Close()
	}
}
func (s scope) listen(name string) (net.Listener, error) {
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: s.prefix + name, Net: "unix"})
	if err != nil {
		return nil, err
	}
	return localListener{l}, nil
}
func (s scope) dial(name string, timeout time.Duration) (net.Conn, error) {
	c, err := net.DialTimeout("unix", s.prefix+name, timeout)
	if err != nil {
		return nil, err
	}
	if !sameUser(c.(*net.UnixConn)) {
		c.Close()
		return nil, errors.New("supervisor UID mismatch")
	}
	return c, nil
}
func (s scope) names() ([]string, error) {
	f, err := os.Open("/proc/net/unix")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	scan := bufio.NewScanner(f)
	var names []string
	for scan.Scan() {
		fields := strings.Fields(scan.Text())
		if len(fields) != 8 || fields[3] != "00010000" {
			continue
		}
		name, ok := strings.CutPrefix(fields[7], s.prefix)
		if ok && validName.MatchString(name) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names, scan.Err()
}

func (v *service) stop(force bool) report {
	end := time.Now().Add(1250 * time.Millisecond)
	forced := false
	termSent := make(map[uint32]bool)
	for {
		r := v.inspect()
		r.Forced = forced
		if r.Active == 0 {
			r.Verified = r.Error == "" && (r.PortState == "free" || r.PortState == "unchecked")
			if !r.Verified && r.Error == "" {
				r.Error = "job exited but TCP port is " + r.PortState
			}
			return r
		}
		if r.Active < 0 {
			return r
		}
		if time.Now().After(end) {
			if forced || !force {
				r.Error = "job still active"
				if !force {
					r.Error += "; retry with --force for job-only termination"
				}
				return r
			}
			forced = true
			end = time.Now().Add(2 * time.Second)
		}
		sig := unix.SIGTERM
		if forced {
			sig = unix.SIGKILL
		}
		if err := signalChildren(r.PIDs, sig, termSent); err != nil {
			r.Error = err.Error()
			return r
		}
		time.Sleep(50 * time.Millisecond)
	}
}
