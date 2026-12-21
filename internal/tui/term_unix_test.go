//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package tui

import (
	"fmt"
	"os"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// TestOpenConsoleKeepsStdoutBlocking: stdin and stdout of a terminal share one open file description,
// so the console must not make stdin non-blocking (writes to stdout would fail with EAGAIN).
func TestOpenConsoleKeepsStdoutBlocking(t *testing.T) {
	var tio syscall.Termios
	if ioctl(0, ioctlGet, unsafe.Pointer(&tio)) != nil {
		t.Skip("stdin is not a terminal")
	}
	c, err := openConsole(false)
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

// TestSuspendedReaderLeavesInput: input typed while suspended is not read by us, and arrives after Resume.
func TestSuspendedReaderLeavesInput(t *testing.T) {
	var tio syscall.Termios
	if ioctl(0, ioctlGet, unsafe.Pointer(&tio)) != nil {
		t.Skip("stdin is not a terminal")
	}
	con, err := openConsole(false)
	must(t, err)
	defer func() { must(t, con.Restore()) }()
	c := con.(*unixConsole)
	must(t, c.Suspend())
	if !typeOnTTY('q') {
		must(t, c.Resume())
		t.Skip("TIOCSTI is not allowed here; run under a driver that sets CLICODER_PTY_INJECT=1")
	}
	select {
	case ev := <-c.keys:
		t.Fatal("read while suspended:", ev)
	case <-time.After(150 * time.Millisecond):
	}
	must(t, c.Resume())
	select {
	case ev := <-c.keys:
		if ev.Rune != 'q' {
			t.Fatal(ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the key typed while suspended was lost")
	}
}

// typeOnTTY queues r as typed input: with TIOCSTI, else by asking the pty driver running this test
// (CLICODER_PTY_INJECT=1) to type it when it sees INJECT-NOW.
func typeOnTTY(r byte) bool {
	if ioctl(0, syscall.TIOCSTI, unsafe.Pointer(&r)) == nil {
		return true
	}
	if os.Getenv("CLICODER_PTY_INJECT") != "1" {
		return false
	}
	fmt.Printf("\nINJECT-NOW %c\n", r)
	time.Sleep(300 * time.Millisecond)
	return true
}
