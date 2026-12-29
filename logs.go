package main

import (
	"strings"
	"sync"
)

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
