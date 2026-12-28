package main

import (
	"encoding/binary"
	"errors"
	"slices"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var getTCP = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")

// TCP_TABLE_OWNER_PID_LISTENER reports LISTEN sockets only, including
// wildcard binds. Use both address families, with native MIB row offsets.
func owners(port int) ([]uint32, error) {
	var result []uint32
	for _, family := range []int{windows.AF_INET, windows.AF_INET6} {
		var size uint32 = 4096
		for {
			if size < 4 || size > 64<<20 {
				return nil, errors.New("invalid TCP table size")
			}
			b := make([]byte, size)
			rc, _, _ := getTCP.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&size)), 0, uintptr(family), 3, 0)
			if syscall.Errno(rc) == windows.ERROR_INSUFFICIENT_BUFFER {
				continue
			}
			if rc != 0 {
				return nil, syscall.Errno(rc)
			}
			stride, off := 24, 8
			if family == windows.AF_INET6 {
				stride, off = 56, 20
			}
			n := int(binary.LittleEndian.Uint32(b))
			if n < 0 || n > (len(b)-4)/stride {
				return nil, errors.New("truncated TCP table")
			}
			for i := 0; i < n; i++ {
				row := b[4+i*stride : 4+(i+1)*stride]
				if int(binary.BigEndian.Uint16(row[off:])) == port {
					result = append(result, binary.LittleEndian.Uint32(row[stride-4:]))
				}
			}
			break
		}
	}
	return result, nil
}

func classify(pids, listeners []uint32) string {
	if len(listeners) == 0 {
		return "free"
	}
	for _, pid := range listeners {
		if pid == 0 {
			return "unknown"
		}
		if !slices.Contains(pids, pid) {
			return "foreign"
		}
	}
	return "owned"
}
