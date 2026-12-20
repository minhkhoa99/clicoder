package tui

import (
	"bytes"
	"syscall"
	"unsafe"
)

// ttyPath is the terminal device of fd, such as /dev/ttys003: macOS kqueue cannot watch the
// /dev/tty alias, which a read deadline needs. /dev/tty when the path is unknown.
func ttyPath(fd uintptr) string {
	var buf [1024]byte // MAXPATHLEN
	_, _, e := syscall.Syscall(syscall.SYS_FCNTL, fd, syscall.F_GETPATH, uintptr(unsafe.Pointer(&buf[0])))
	if i := bytes.IndexByte(buf[:], 0); e == 0 && i > 0 {
		return string(buf[:i])
	}
	return "/dev/tty"
}
