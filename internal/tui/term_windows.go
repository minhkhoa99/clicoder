package tui

import (
	"errors"
	"os"
	"syscall"
	"time"
	"unsafe"
)

const (
	enterExtra = ""
	leaveExtra = ""

	recordsPerRead = 128
	keyEvent       = 1
	sizeEvent      = 4
	utf8CodePage   = 65001
	// pasteGrace is how long an Enter that ends a read waits for the rest of a paste.
	pasteGrace = 15 * time.Millisecond
)

var (
	kernel32        = syscall.NewLazyDLL("kernel32.dll")
	procSetMode     = kernel32.NewProc("SetConsoleMode")
	procReadInput   = kernel32.NewProc("ReadConsoleInputW")
	procPeekInput   = kernel32.NewProc("PeekConsoleInputW")
	procBufferInfo  = kernel32.NewProc("GetConsoleScreenBufferInfo")
	procGetOutputCP = kernel32.NewProc("GetConsoleOutputCP")
	procSetOutputCP = kernel32.NewProc("SetConsoleOutputCP")
)

// openConsole switches the console to raw key records and VT output. Input stays in record
// mode (no VT input) so Shift+Enter keeps its Shift state.
func openConsole() (console, error) {
	in, err1 := syscall.GetStdHandle(syscall.STD_INPUT_HANDLE)
	out, err2 := syscall.GetStdHandle(syscall.STD_OUTPUT_HANDLE)
	c := &winConsole{in: uintptr(in), out: uintptr(out)}
	if err1 != nil || err2 != nil || syscall.GetConsoleMode(in, &c.inMode) != nil ||
		syscall.GetConsoleMode(out, &c.outMode) != nil {
		return nil, ErrNotTerminal
	}
	c.cp, _, _ = procGetOutputCP.Call()
	// off: processed input 0x1, line 0x2, echo 0x4, VT input 0x200; on: window 0x8, extended 0x80
	if err := setMode(c.in, c.inMode&^(0x1|0x2|0x4|0x200)|0x8|0x80); err != nil {
		return nil, err
	}
	// on: processed output 0x1, VT processing 0x4, no auto return 0x8
	if err := setMode(c.out, c.outMode|0x1|0x4|0x8); err != nil {
		_ = setMode(c.in, c.inMode)
		return nil, err
	}
	_, _, _ = procSetOutputCP.Call(utf8CodePage)
	c.w, c.h, _ = c.Size()
	return c, nil
}

func setMode(h uintptr, mode uint32) error {
	if r, _, err := procSetMode.Call(h, uintptr(mode)); r == 0 {
		return err
	}
	return nil
}

// Read blocks for input records and decodes them; a size change becomes a KeyResize.
func (c *winConsole) Read() ([]Event, error) {
	var recs [recordsPerRead]inputRecord
	var n uint32
	r, _, err := procReadInput.Call(c.in, uintptr(unsafe.Pointer(&recs[0])), recordsPerRead,
		uintptr(unsafe.Pointer(&n)))
	if r == 0 {
		return nil, err
	}
	var keys []keyRecord
	resized := false
	for _, rec := range recs[:n] {
		switch rec.Type {
		case keyEvent:
			keys = append(keys, toKeyRecord(rec.Data))
		case sizeEvent:
			resized = true
		}
	}
	evs := c.dec.decode(keys, pasteMore(keys, c.keyPending, func() { time.Sleep(pasteGrace) }))
	// Some terminals send no size records, so the size is checked after every read too.
	if w, h, err := c.Size(); err == nil && (resized || w != c.w || h != c.h) {
		c.w, c.h = w, h
		evs = append(evs, Event{Key: KeyResize, W: w, H: h})
	}
	return evs, nil
}

// keyPending reports whether a key-down record is already queued (a paste in progress).
func (c *winConsole) keyPending() bool {
	var recs [16]inputRecord
	var n uint32
	if r, _, _ := procPeekInput.Call(c.in, uintptr(unsafe.Pointer(&recs[0])), 16, uintptr(unsafe.Pointer(&n))); r == 0 {
		return false
	}
	for _, rec := range recs[:n] {
		if rec.Type == keyEvent && toKeyRecord(rec.Data).Down {
			return true
		}
	}
	return false
}

// Size is the visible window, not the scroll buffer.
func (c *winConsole) Size() (w, h int, err error) {
	var info consoleInfo
	if r, _, e := procBufferInfo.Call(c.out, uintptr(unsafe.Pointer(&info))); r == 0 {
		return 0, 0, e
	}
	return int(info.Window[2]-info.Window[0]) + 1, int(info.Window[3]-info.Window[1]) + 1, nil
}

func (c *winConsole) Write(p []byte) (int, error) { return os.Stdout.Write(p) }

// Restore puts back the modes and code page the console had.
func (c *winConsole) Restore() error {
	_, _, _ = procSetOutputCP.Call(c.cp)
	return errors.Join(setMode(c.in, c.inMode), setMode(c.out, c.outMode))
}
