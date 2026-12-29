package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// A launch owns a kernel job for its whole lifetime. No process lookup by
// executable name, PID or port is ever used as permission to terminate.
type job struct {
	handle windows.Handle
	root   windows.ProcessInformation
	logs   tail
}

type tail struct {
	sync.Mutex
	data []byte
}

const maxLog = 64 << 10

func (t *tail) Write(p []byte) (int, error) {
	t.Lock()
	defer t.Unlock()
	t.data = append(t.data, p...)
	if len(t.data) > maxLog {
		t.data = t.data[len(t.data)-maxLog:]
	}
	return len(p), nil
}
func (t *tail) String() string {
	t.Lock()
	defer t.Unlock()
	return string(t.data)
}

// Count a trailing newline as part of the preceding line. Preserve CRLF
// and any partial final line exactly as the supervisor captured them.
func lastLines(log string, count int) string {
	if count <= 0 {
		return ""
	}
	end := len(strings.TrimSuffix(log, "\n"))
	for i := end - 1; i >= 0; i-- {
		if log[i] == '\n' {
			count--
			if count == 0 {
				return log[i+1:]
			}
		}
	}
	return log
}

func command(args []string) (string, string, error) {
	path, err := exec.LookPath(args[0])
	if err != nil {
		return "", "", err
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return "", "", err
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".cmd", ".bat":
		// cmd.exe parses a language, unlike CreateProcess. Accept only simple
		// literal arguments here. Complex shell syntax requires an explicit shell.
		words := append([]string{path}, args[1:]...)
		for i, w := range words {
			if strings.ContainsAny(w, "\"&|<>^%!()\r\n") {
				return "", "", errors.New("unsafe batch argument: invoke the executable directly")
			}
			words[i] = "\"" + w + "\""
		}
		dir, err := windows.GetSystemDirectory()
		if err != nil {
			return "", "", err
		}
		shell := filepath.Join(dir, "cmd.exe")
		return shell, windows.ComposeCommandLine([]string{shell}) + " /d /v:off /s /c \"" + strings.Join(words, " ") + "\"", nil
	}
	return path, windows.ComposeCommandLine(append([]string{path}, args[1:]...)), nil
}

func launch(args []string) (*job, error) {
	path, line, err := command(args)
	if err != nil {
		return nil, err
	}
	app, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	cmd, err := windows.UTF16PtrFromString(line)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	j := &job{handle: h}
	ok := false
	defer func() {
		if !ok {
			windows.CloseHandle(h)
		}
	}()
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(h, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
	if err != nil {
		return nil, err
	}

	// Assign the job atomically at creation. This closes the race between
	// spawning a wrapper and its first child, even if the supervisor crashes.
	attrs, err := windows.NewProcThreadAttributeList(2)
	if err != nil {
		return nil, err
	}
	defer attrs.Delete()
	const jobList = 0x0002000d // PROC_THREAD_ATTRIBUTE_JOB_LIST
	if err = attrs.Update(jobList, unsafe.Pointer(&h), unsafe.Sizeof(h)); err != nil {
		return nil, fmt.Errorf("job list: %w", err)
	}
	input, err := os.Open(os.DevNull)
	if err != nil {
		return nil, err
	}
	defer input.Close()
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer w.Close()
	defer func() {
		if !ok {
			r.Close()
		}
	}()
	handles := [2]windows.Handle{windows.Handle(input.Fd()), windows.Handle(w.Fd())}
	for _, f := range handles {
		if err = windows.SetHandleInformation(f, windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT); err != nil {
			return nil, err
		}
	}
	if err = attrs.Update(windows.PROC_THREAD_ATTRIBUTE_HANDLE_LIST, unsafe.Pointer(&handles[0]), unsafe.Sizeof(handles)); err != nil {
		return nil, err
	}
	var si windows.StartupInfoEx
	si.Cb = uint32(unsafe.Sizeof(si))
	si.ProcThreadAttributeList = attrs.List()
	si.Flags = windows.STARTF_USESTDHANDLES | windows.STARTF_USESHOWWINDOW
	si.ShowWindow = windows.SW_HIDE
	si.StdInput, si.StdOutput, si.StdErr = handles[0], handles[1], handles[1]
	flags := uint32(windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_NEW_PROCESS_GROUP)
	if err = windows.CreateProcess(app, cmd, nil, nil, true, flags, nil, nil, &si.StartupInfo, &j.root); err != nil {
		return nil, fmt.Errorf("start in Windows job: %w", err)
	}
	windows.CloseHandle(j.root.Thread)
	ok = true
	go func() { defer r.Close(); io.Copy(&j.logs, r) }()
	return j, nil
}

func (j *job) close() {
	windows.CloseHandle(j.handle)
	windows.CloseHandle(j.root.Process)
}

func (j *job) pids() ([]uint32, error) {
	// JOBOBJECT_BASIC_PROCESS_ID_LIST has two DWORDs followed by ULONG_PTRs.
	for capacity := 16; capacity <= 65536; capacity *= 2 {
		buf := make([]uintptr, capacity+2)
		ptr := unsafe.Pointer(&buf[0])
		err := windows.QueryInformationJobObject(j.handle, windows.JobObjectBasicProcessIdList, uintptr(ptr), uint32(8+capacity*int(unsafe.Sizeof(buf[0]))), nil)
		if errors.Is(err, windows.ERROR_MORE_DATA) {
			continue
		}
		if err != nil {
			return nil, err
		}
		header := (*[2]uint32)(ptr)
		if header[0] != header[1] || int(header[1]) > capacity {
			continue
		}
		ids := make([]uint32, header[1])
		for i, pid := range unsafe.Slice((*uintptr)(unsafe.Add(ptr, 8)), len(ids)) {
			ids[i] = uint32(pid)
		}
		return ids, nil
	}
	return nil, errors.New("job membership changed too quickly or exceeded limit")
}
