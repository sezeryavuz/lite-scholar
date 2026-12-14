// SPDX-License-Identifier: Apache-2.0
package main

import (
	"errors"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

func privateLimits() error {
	b, err := os.ReadFile("/sys/fs/cgroup/memory.max")
	if err != nil {
		return errors.New("cgroup v2 memory limit unavailable")
	}
	cap, err := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
	if err != nil || cap > 1<<30 || cap < 128<<20 {
		return errors.New("require 128 MiB to 1 GiB memory ceiling")
	}
	return nil
}

func dropPrivileges(exe string) error {
	if syscall.Setgroups([]int{}) != nil || syscall.Setgid(10001) != nil || syscall.Setuid(10001) != nil {
		return errors.New("cannot drop volume setup privileges")
	}
	return syscall.Exec(exe, []string{exe, "private"}, os.Environ())
}

// The static, metadata-only service accepts connections, but cannot
// initiate one or launch a helper. Apply to every thread before listening.
func confinePrivate() error {
	nr, arch, execAt := uintptr(317), uint32(0xc000003e), uint32(322)
	switch runtime.GOARCH {
	case "arm64":
		nr, arch, execAt = 277, 0xc00000b7, 281
	case "amd64":
	default:
		return privateErr
	}
	if _, _, e := syscall.RawSyscall6(syscall.SYS_PRCTL, 38, 1, 0, 0, 0, 0); e != 0 {
		return errors.New("no-new-privileges unavailable")
	}
	f := []syscall.SockFilter{
		{Code: 0x20, K: 4}, {Code: 0x15, K: arch, Jt: 1}, {Code: 0x06, K: 0x80000000},
		{Code: 0x20, K: 0}, {Code: 0x35, K: 0x40000000, Jf: 1}, {Code: 0x06, K: 0x00050001},
	}
	for _, n := range []uint32{syscall.SYS_CONNECT, syscall.SYS_EXECVE, execAt, 425, 426, 427} {
		f = append(f, syscall.SockFilter{Code: 0x15, K: n, Jf: 1}, syscall.SockFilter{Code: 0x06, K: 0x00050001})
	}
	f = append(f, syscall.SockFilter{Code: 0x06, K: 0x7fff0000})
	prog := syscall.SockFprog{Len: uint16(len(f)), Filter: &f[0]}
	r, _, e := syscall.Syscall(nr, 1, 1, uintptr(unsafe.Pointer(&prog)))
	runtime.KeepAlive(f)
	if e != 0 || r != 0 {
		return errors.New("process containment unavailable")
	}
	return nil
}
