//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package tui

import (
	"context"
	"errors"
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
	leaveExtra = "\x1b[<u\x1b[?2004l\x1b[?1006l\x1b[?1000l"
	// mouse button and wheel reports, in SGR form
	mouseOn = "\x1b[?1000h\x1b[?1006h"

	escWait = 50 * time.Millisecond
)

// IsTerminal reports whether stdin and stdout are both a terminal.
func IsTerminal() bool {
	var t syscall.Termios
	return ioctl(os.Stdin.Fd(), ioctlGet, unsafe.Pointer(&t)) == nil &&
		ioctl(os.Stdout.Fd(), ioctlGet, unsafe.Pointer(&t)) == nil
}

// openConsole puts the tty in raw mode and starts reading keys and resize signals. Keys are read
// from a new open of /dev/tty: Go makes it non-blocking, so a read deadline can stop the reader for
// Suspend, while stdin and stdout, which share their open file description, stay blocking.
func openConsole(mouse bool) (console, error) {
	fd := os.Stdin.Fd()
	var old, out syscall.Termios
	if ioctl(fd, ioctlGet, unsafe.Pointer(&old)) != nil || ioctl(os.Stdout.Fd(), ioctlGet, unsafe.Pointer(&out)) != nil {
		return nil, ErrNotTerminal
	}
	c := &unixConsole{
		fd: fd, old: old, keys: make(chan Event, 64), winch: make(chan os.Signal, 1), done: make(chan struct{}),
		mouse: mouse,
	}
	in, err := os.OpenFile(ttyPath(fd), os.O_RDONLY|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, ErrNotTerminal
	}
	c.in = in
	if err := c.raw(); err != nil {
		_ = in.Close()
		return nil, err
	}
	signal.Notify(c.winch, syscall.SIGWINCH)
	c.startReader()
	return c, nil
}

// raw sets raw mode.
func (c *unixConsole) raw() error {
	raw := makeRaw(c.old)
	return ioctl(c.fd, ioctlSet, unsafe.Pointer(&raw))
}

// cooked gives the tty back its settings.
func (c *unixConsole) cooked() error { return ioctl(c.fd, ioctlSet, unsafe.Pointer(&c.old)) }

// startReader decodes stdin into c.keys until stopped; the end of the input closes c.done.
func (c *unixConsole) startReader() {
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	c.stop, c.stopped, c.reading = cancel, stopped, true
	go func() {
		vtEvents(ctx, c.in, c.keys, escWait)
		if ctx.Err() == nil {
			close(c.done)
		}
		close(stopped)
	}()
}

// Suspend stops the reader, leaves the full screen and gives the tty its settings back.
func (c *unixConsole) Suspend() error {
	if err := c.in.SetReadDeadline(time.Time{}); err != nil {
		return err // not pollable: the reader cannot be stopped, so do not hand the tty over
	}
	c.stop()                             // before the deadline, so the reader's end is not taken for the end of input
	_ = c.in.SetReadDeadline(time.Now()) // pollable was checked just above
	<-c.stopped
	c.reading = false
	_, werr := c.Write([]byte(leaveExtra + leaveAlt))
	return errors.Join(werr, c.cooked())
}

// Resume sets raw mode again, enters the full screen and restarts the reader.
func (c *unixConsole) Resume() error {
	err := c.raw()
	if err == nil {
		_, err = c.Write([]byte(enterSeq(c.mouse)))
	}
	err = errors.Join(err, c.in.SetReadDeadline(time.Time{}))
	if !c.reading { // a Suspend that failed early left the reader running
		c.startReader()
	}
	return err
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
	c.stop()
	return errors.Join(c.cooked(), c.in.Close())
}
