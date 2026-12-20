//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package tui

import (
	"syscall"
	"testing"
	"unsafe"
)

// TestOpenConsoleKeepsStdoutBlocking: stdin and stdout of a terminal share one open file description,
// so the console must not make stdin non-blocking (writes to stdout would fail with EAGAIN).
func TestOpenConsoleKeepsStdoutBlocking(t *testing.T) {
	var tio syscall.Termios
	if ioctl(0, ioctlGet, unsafe.Pointer(&tio)) != nil {
		t.Skip("stdin is not a terminal")
	}
	c, err := openConsole()
	must(t, err)
	defer func() { must(t, c.Restore()) }()
	for _, fd := range []uintptr{0, 1} {
		fl, _, e := syscall.Syscall(syscall.SYS_FCNTL, fd, syscall.F_GETFL, 0)
		if e != 0 || fl&syscall.O_NONBLOCK != 0 {
			t.Fatalf("fd %d is non-blocking (flags %#x, err %v)", fd, fl, e)
		}
	}
	must(t, c.Suspend())
	must(t, c.Resume())
}
