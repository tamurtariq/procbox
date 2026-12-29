package main

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

type job struct {
	root uint32
	code int
	logs tail
}

func launch(args []string) (*job, error) {
	if err := unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0); err != nil {
		return nil, fmt.Errorf("enable child subreaper: %w", err)
	}
	// Check for usable pidfds before launching anything.
	fd, err := unix.PidfdOpen(os.Getpid(), 0)
	if err != nil {
		return nil, fmt.Errorf("Linux pidfd support required: %w", err)
	}
	defer unix.Close(fd)
	if err = unix.PidfdSendSignal(fd, 0, nil, 0); err != nil {
		return nil, err
	}
	// ECHILD for our own pidfd means waitid supports P_PIDFD here.
	var info unix.Siginfo
	if err = unix.Waitid(unix.P_PIDFD, fd, &info, unix.WEXITED|unix.WNOHANG|unix.WNOWAIT, nil); !errors.Is(err, unix.ECHILD) {
		return nil, fmt.Errorf("Linux waitid(P_PIDFD) unavailable: %v", err)
	}
	if _, err = os.ReadFile("/proc/thread-self/children"); err != nil {
		return nil, fmt.Errorf("Linux /proc child enumeration unavailable: %w", err)
	}
	rd, wr, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer wr.Close()
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdout = wr
	cmd.Stderr = wr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err = cmd.Start(); err != nil {
		rd.Close()
		return nil, err
	}
	j := &job{root: uint32(cmd.Process.Pid)}
	// The supervisor owns exactly one launch. wait4 also reaps any orphaned
	// grandchildren, even after their launcher exits or they call setsid.
	cmd.Process.Release()
	go func() { defer rd.Close(); io.Copy(&j.logs, rd) }()
	return j, nil
}

func (j *job) rootPID() uint32        { return j.root }
func (j *job) exitCode() (int, error) { return j.code, nil }

func (j *job) reap() (bool, error) {
	for {
		var st unix.WaitStatus
		pid, err := unix.Wait4(-1, &st, unix.WNOHANG, nil)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if errors.Is(err, unix.ECHILD) {
			return true, nil
		}
		if err != nil || pid == 0 {
			return false, err
		}
		if uint32(pid) == j.root {
			j.code = st.ExitStatus()
			if st.Signaled() {
				j.code = 128 + int(st.Signal())
			}
		}
	}
}

// Linux pid_t is signed. Keep IDs positive and representable in both
// the report's uint32 and the int passed to pidfd_open.
func parsePID(field string) (uint32, error) {
	n, err := strconv.ParseUint(field, 10, 64)
	if err != nil || n == 0 || n > math.MaxInt32 {
		return 0, errors.New("invalid PID in Linux process table")
	}
	return uint32(n), nil
}

// Enumerate every thread's children. A snapshot can race with a reparent.
// Only ECHILD from wait4 can certify that the whole launch is gone.
func (j *job) pids() ([]uint32, error) {
	for attempt := 0; attempt < 5; attempt++ {
		empty, err := j.reap()
		if err != nil || empty {
			return []uint32{}, err
		}
		ids := []uint32{uint32(os.Getpid())}
		seen := map[uint32]bool{ids[0]: true}
		for i := 0; i < len(ids); i++ {
			dir := fmt.Sprintf("/proc/%d/task", ids[i])
			tasks, err := os.ReadDir(dir)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return nil, err
			}
			for _, t := range tasks {
				data, err := os.ReadFile(dir + "/" + t.Name() + "/children")
				if os.IsNotExist(err) {
					continue
				}
				if err != nil {
					return nil, err
				}
				for _, field := range strings.Fields(string(data)) {
					pid, err := parsePID(field)
					if err != nil {
						return nil, err
					}
					if !seen[pid] {
						seen[pid] = true
						ids = append(ids, pid)
					}
				}
			}
		}
		if len(ids) > 1 {
			return ids[1:], nil
		}
		time.Sleep(5 * time.Millisecond)
	}
	return nil, errors.New("cannot enumerate Linux descendants via /proc")
}

// A pidfd pins identity across PID reuse. waitid verifies that the pinned
// process is our direct child before signaling. Deeper children become
// eligible only after their parent exits and the kernel reparents them.
func signalChildren(ids []uint32, sig unix.Signal, termSent map[uint32]bool) error {
	for _, pid := range ids {
		if pid == 0 || pid > math.MaxInt32 {
			return errors.New("invalid process ID for pidfd")
		}
		if sig == unix.SIGTERM && termSent[pid] {
			continue
		}
		fd, err := unix.PidfdOpen(int(pid), 0)
		if errors.Is(err, unix.ESRCH) {
			continue
		}
		if err != nil {
			return err
		}
		var info unix.Siginfo
		err = unix.Waitid(unix.P_PIDFD, fd, &info, unix.WEXITED|unix.WNOHANG|unix.WNOWAIT, nil)
		if err == nil {
			err = unix.PidfdSendSignal(fd, sig, nil, 0)
			if err == nil && sig == unix.SIGTERM && termSent != nil {
				termSent[pid] = true
			}
		}
		unix.Close(fd)
		if err != nil && !errors.Is(err, unix.ECHILD) && !errors.Is(err, unix.ESRCH) {
			return err
		}
	}
	return nil
}

func (j *job) close() {
	end := time.Now().Add(3 * time.Second)
	for time.Now().Before(end) {
		ids, err := j.pids()
		if err == nil && len(ids) == 0 {
			return
		}
		if err == nil {
			_ = signalChildren(ids, unix.SIGKILL, nil)
		}
		time.Sleep(25 * time.Millisecond)
	}
}
