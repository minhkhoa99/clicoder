//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package tui

import (
	"context"
	"os"
	"syscall"
)

// unixConsole is a tty in raw mode: the termios to restore and the channels its readers fill.
type unixConsole struct {
	fd     uintptr
	old    syscall.Termios
	keys   chan Event
	winch  chan os.Signal
	done   chan struct{}
	cancel context.CancelFunc
}

// winsize is the struct TIOCGWINSZ fills.
type winsize struct {
	Row, Col, X, Y uint16
}
