package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// start creates one hidden supervisor for this launch. The startup pipe belongs
// to this child only. A duplicate name can never make an older job look ready.
func (s scope) start(name string, port int, args []string, asJSON bool) (int, error) {
	exe, err := os.Executable()
	if err != nil {
		return 1, err
	}
	params := []string{"_supervise", "--name", name, "--port", strconv.Itoa(port), "--"}
	child := exec.Command(exe, append(params, args...)...)
	// A separate hidden console allows a targeted CTRL_BREAK even after the
	// original terminal exits. Outer job restrictions are still inherited.
	child.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NEW_CONSOLE}
	read, write, err := os.Pipe()
	if err != nil {
		return 1, err
	}
	defer read.Close()
	child.Stdout = write
	child.Stderr = write
	err = child.Start()
	write.Close()
	if err != nil {
		return 1, err
	}
	defer child.Process.Release()
	// The worker closes its startup handle as soon as the port is owned.
	type reply struct {
		data []byte
		err  error
	}
	done := make(chan reply, 1)
	go func() {
		data, err := io.ReadAll(io.LimitReader(read, 1<<20))
		done <- reply{data, err}
	}()
	var r report
	select {
	case response := <-done:
		if response.err != nil {
			child.Process.Kill()
			return 1, response.err
		}
		if json.Unmarshal(response.data, &r) != nil || r.Name != name || r.Port != port || r.PortState != "owned" || r.ID == "" || r.Workspace != s.dir {
			child.Process.Kill()
			msg := strings.TrimSpace(string(response.data))
			if msg == "" {
				msg = "supervisor exited before startup"
			}
			return 1, errors.New(strings.TrimPrefix(msg, "procbox: "))
		}
	case <-time.After(20 * time.Second):
		child.Process.Kill()
		return 1, errors.New("supervisor startup timed out")
	}
	if asJSON {
		return 0, json.NewEncoder(os.Stdout).Encode(r)
	}
	fmt.Printf("%s  started  tcp=%d (%s)  id=%s\n", name, port, r.PortState, r.ID)
	return 0, nil
}

// Report TCP ownership, not application health. Any failed start unwinds
// run's job handle, leaving other runs and foreign listeners alone.
func (v *service) ready() error {
	deadline := time.Now().Add(15 * time.Second)
	for {
		r := v.inspect()
		switch {
		case r.Error != "":
			return errors.New(r.Error)
		case r.Active == 0:
			return fmt.Errorf("command exited before listening on TCP port %d", r.Port)
		case r.PortState == "foreign":
			return fmt.Errorf("another process holds TCP port %d", r.Port)
		case r.PortState == "owned":
			if err := json.NewEncoder(os.Stdout).Encode(r); err != nil {
				return err
			}
			os.Stdout.Close()
			os.Stderr.Close()
			return nil
		case time.Now().After(deadline):
			return fmt.Errorf("job did not own TCP port %d within 15 seconds", r.Port)
		}
		time.Sleep(60 * time.Millisecond)
	}
}
