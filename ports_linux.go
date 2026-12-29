package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// Match LISTEN inodes against descriptors of this launch only. Never select
// a termination target using the TCP tables.
func listenerState(port int, ids []uint32) ([]uint32, string, error) {
	want := fmt.Sprintf(":%04X", port)
	sockets := map[string]bool{}
	for _, path := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		f, err := os.Open(path)
		if os.IsNotExist(err) && strings.HasSuffix(path, "6") {
			continue
		}
		if err != nil {
			return nil, "unknown", err
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			cols := strings.Fields(sc.Text())
			if len(cols) < 10 || cols[3] != "0A" || !strings.HasSuffix(cols[1], want) {
				continue
			}
			sockets["socket:["+cols[9]+"]"] = true
		}
		f.Close()
		if err = sc.Err(); err != nil {
			return nil, "unknown", err
		}
	}
	if len(sockets) == 0 {
		return nil, "free", nil
	}
	var owners []uint32
	for _, pid := range ids {
		dir := fmt.Sprintf("/proc/%d/fd", pid)
		files, err := os.ReadDir(dir)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, "unknown", err
		}
		found := false
		for _, file := range files {
			target, err := os.Readlink(dir + "/" + file.Name())
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return nil, "unknown", err
			}
			if sockets[target] {
				found = true
				delete(sockets, target)
			}
		}
		if found {
			owners = append(owners, pid)
		}
	}
	if len(sockets) > 0 {
		return owners, "foreign", nil
	}
	return owners, "owned", nil
}
