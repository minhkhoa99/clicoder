//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package tui

import (
	"context"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"
	"unsafe"
)

const (
	// bracketed paste, then the kitty keyboard protocol (Shift+Enter arrives as ESC[13;2u)
	enterExtra = "\x1b[?2004h\x1b[>1u"
	leaveExtra = "\x1b[<u\x1b[?2004l"

	escWait = 50 * time.Millisecond
)

// openConsole puts the tty in raw mode and starts reading keys and resize signals.
func openConsole() (console, error) {
	fd := os.Stdin.Fd()
	var old, out syscall.Termios
	if ioctl(fd, ioctlGet, unsafe.Pointer(&old)) != nil || ioctl(os.Stdout.Fd(), ioctlGet, unsafe.Pointer(&out)) != nil {
		return nil, ErrNotTerminal
	}
	raw := makeRaw(old)
	if err := ioctl(fd, ioctlSet, unsafe.Pointer(&raw)); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	c := &unixConsole{
		fd: fd, old: old, keys: make(chan Event, 64), winch: make(chan os.Signal, 1), done: make(chan struct{}),
		cancel: cancel,
	}
	signal.Notify(c.winch, syscall.SIGWINCH)
	go func() {
		vtEvents(ctx, os.Stdin, c.keys, escWait)
		close(c.done)
	}()
	return c, nil
}

// makeRaw is cfmakeraw: no echo, no line buffering, no signals, 8-bit bytes.
func makeRaw(t syscall.Termios) syscall.Termios {
	t.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP | syscall.INLCR |
		syscall.IGNCR | syscall.ICRNL | syscall.IXON
	t.Oflag &^= syscall.OPOST
	t.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN
	t.Cflag &^= syscall.CSIZE | syscall.PARENB
	t.Cflag |= syscall.CS8
	t.Cc[syscall.VMIN], t.Cc[syscall.VTIME] = 1, 0
	return t
}

func ioctl(fd, req uintptr, arg unsafe.Pointer) error {
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, req, uintptr(arg)); e != 0 {
		return e
	}
	return nil
}

// Read waits for keys (taking every key already queued) or a resize.
func (c *unixConsole) Read() ([]Event, error) {
	select {
	case ev := <-c.keys:
		evs := []Event{ev}
		for len(evs) < cap(c.keys) {
			select {
			case ev := <-c.keys:
				evs = append(evs, ev)
			default:
				return evs, nil
			}
		}
		return evs, nil
	case <-c.winch:
		w, h, err := c.Size()
		return []Event{{Key: KeyResize, W: w, H: h}}, err
	case <-c.done:
		return nil, io.EOF
	}
}

// Size asks the tty for its rows and columns.
func (c *unixConsole) Size() (w, h int, err error) {
	var ws winsize
	if err := ioctl(os.Stdout.Fd(), syscall.TIOCGWINSZ, unsafe.Pointer(&ws)); err != nil {
		return 0, 0, err
	}
	return int(ws.Col), int(ws.Row), nil
}

func (c *unixConsole) Write(p []byte) (int, error) { return os.Stdout.Write(p) }

// Restore stops the readers and puts back the tty settings.
func (c *unixConsole) Restore() error {
	signal.Stop(c.winch)
	c.cancel()
	return ioctl(c.fd, ioctlSet, unsafe.Pointer(&c.old))
}
