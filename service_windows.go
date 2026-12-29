package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
	"net"
	"os"
	"sort"
	"strings"
	"syscall"
	"time"
)

const pipeRoot = "\\\\.\\pipe\\"

var stopSignals = []os.Signal{os.Interrupt}

func platformScope(dir string) (scope, error) {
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

func (s scope) dial(name string, timeout time.Duration) (net.Conn, error) {
	return winio.DialPipe(pipeRoot+s.prefix+name, &timeout)
}
func (s scope) listen(name string) (net.Listener, error) {
	return winio.ListenPipe(pipeRoot+s.prefix+name, &winio.PipeConfig{SecurityDescriptor: s.acl})
}
func listenerState(port int, ids []uint32) ([]uint32, string, error) {
	owners, err := owners(port)
	return owners, classify(ids, owners), err
}
func (j *job) rootPID() uint32 { return j.root.ProcessId }
func (j *job) exitCode() (int, error) {
	var code uint32
	err := windows.GetExitCodeProcess(j.root.Process, &code)
	return int(code), err
}
func supervisorAttrs() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NEW_CONSOLE}
}
func abortSupervisor(p *os.Process) { _ = p.Kill() }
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

func linked(info os.FileInfo) bool {
	attrs, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return info.Mode()&os.ModeSymlink != 0 || ok && attrs.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0
}
