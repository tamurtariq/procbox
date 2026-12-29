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
	"time"
)

// start creates one hidden supervisor for this launch. The startup pipe belongs
// to this child only. A duplicate name can never make an older job look ready.
func (s scope) start(name string, port int, args []string, asJSON bool, probe readiness) (int, error) {
	exe, err := os.Executable()
	if err != nil {
		return 1, err
	}
	params := []string{"_supervise", "--name", name, "--port", strconv.Itoa(port), "--timeout", probe.timeout.String()}
	if probe.path != "" {
		params = append(params, "--http="+probe.path)
	}
	params = append(params, "--")
	child := exec.Command(exe, append(params, args...)...)
	child.SysProcAttr = supervisorAttrs()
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
			abortSupervisor(child.Process)
			return 1, response.err
		}
		if json.Unmarshal(response.data, &r) != nil || r.Name != name || r.Port != port || r.PortState != "owned" || r.ID == "" || r.Workspace != s.dir || (probe.path != "" && r.HTTPStatus/100 != 2) {
			abortSupervisor(child.Process)
			msg := strings.TrimSpace(string(response.data))
			if msg == "" {
				msg = "supervisor exited before startup"
			}
			return 1, errors.New(strings.TrimPrefix(msg, "procbox: "))
		}
	case <-time.After(probe.timeout + 5*time.Second):
		abortSupervisor(child.Process)
		return 1, errors.New("supervisor startup timed out")
	}
	if asJSON {
		return 0, json.NewEncoder(os.Stdout).Encode(r)
	}
	fmt.Printf("%s  started  tcp=%d (%s)  id=%s", name, port, r.PortState, r.ID)
	if r.HTTPStatus != 0 {
		fmt.Printf("  http=%d", r.HTTPStatus)
	}
	fmt.Println()
	return 0, nil
}

// Failure unwinds the supervised job. The parent receives success only after
// all requested readiness checks have passed.
func (v *service) ready(probe readiness) error {
	r, err := probe.wait(func(time.Time) (report, error) { return v.inspect(), nil })
	if err != nil {
		return err
	}
	if err := json.NewEncoder(os.Stdout).Encode(r); err != nil {
		return err
	}
	os.Stdout.Close()
	os.Stderr.Close()
	return nil
}
