package main

import (
	"io"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"syscall"
	"unsafe"
)

var detached = &syscall.SysProcAttr{Setsid: true}

func yield() { syscall.Setpriority(syscall.PRIO_PROCESS, 0, 10) }

// fwdSig is what each signal was set to when this program started. The runtime puts its own handlers in place before any code here runs,
// and nothing else keeps the old state. Reading it needs the linker flag -checklinkname=0; without that the build fails.
//
//go:linkname fwdSig runtime.fwdSig
var fwdSig [65]uintptr

// keepIgnored gives the command the ignored signals that its caller chose, such as those of "trap ” PIPE".
func keepIgnored() {
	for n := 1; n < len(fwdSig); n++ {
		if fwdSig[n] == 1 {
			signal.Ignore(syscall.Signal(n))
		}
	}
}

// ownFiles closes every open file above 2 at the next exec, unless it is passed on by name.
func ownFiles() {
	es, _ := os.ReadDir("/proc/self/fd")
	for _, e := range es {
		if n, err := strconv.Atoi(e.Name()); err == nil && n > 2 {
			syscall.CloseOnExec(n)
		}
	}
}

// takeInput reads a pipe to its end, before the command starts, and gives the command a copy in memory. A file is left as it is, with its
// position; whoever looks at the input reads it without moving that.
func takeInput() (*os.File, error) {
	if fi, err := os.Stdin.Stat(); err != nil || fi.Mode().IsRegular() || fi.Mode()&os.ModeCharDevice != 0 {
		return os.Stdin, err
	}
	call, ok := map[string]uintptr{"amd64": 319, "arm64": 279}[runtime.GOARCH]
	if !ok {
		return nil, syscall.ENOSYS
	}
	name := []byte("input\x00")
	fd, _, no := syscall.Syscall(call, uintptr(unsafe.Pointer(&name[0])), 1, 0) // memfd_create, closed at exec
	if no != 0 {
		return nil, no
	}
	f := os.NewFile(fd, "input")
	if _, err := io.Copy(f, os.Stdin); err != nil {
		return nil, err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	return f, syscall.Dup3(int(f.Fd()), 0, 0)
}
