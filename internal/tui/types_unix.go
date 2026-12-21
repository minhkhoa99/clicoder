//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package tui

import (
	"context"
	"os"
	"syscall"
)

// unixConsole is a tty in raw mode: the termios to restore and the channels its readers fill.
// stop ends the current reader, which closes stopped; done is closed at the end of the input.
type unixConsole struct {
	fd      uintptr
	old     syscall.Termios
	in      *os.File
	keys    chan Event
	winch   chan os.Signal
	done    chan struct{}
	stop    context.CancelFunc
	stopped chan struct{}
	reading bool // a reader goroutine is running
	mouse   bool // ask the terminal for mouse reports
}

// winsize is the struct TIOCGWINSZ fills.
type winsize struct {
	Row, Col, X, Y uint16
}
