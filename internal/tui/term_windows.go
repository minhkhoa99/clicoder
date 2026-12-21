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
	mouseOn    = "" // the console mode asks for mouse records instead

	recordsPerRead = 128
	keyEvent       = 1
	mouseEvent     = 2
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
	procCreateEvent = kernel32.NewProc("CreateEventW")
	procSetEvent    = kernel32.NewProc("SetEvent")
	procResetEvent  = kernel32.NewProc("ResetEvent")
	procWaitMulti   = kernel32.NewProc("WaitForMultipleObjects")
)

// IsTerminal reports whether stdin and stdout are both a console.
func IsTerminal() bool {
	var m uint32
	in, err1 := syscall.GetStdHandle(syscall.STD_INPUT_HANDLE)
	out, err2 := syscall.GetStdHandle(syscall.STD_OUTPUT_HANDLE)
	return err1 == nil && err2 == nil && syscall.GetConsoleMode(in, &m) == nil &&
		syscall.GetConsoleMode(out, &m) == nil
}

// openConsole switches the console to raw key records and VT output. Input stays in record
// mode (no VT input) so Shift+Enter keeps its Shift state.
func openConsole(mouse bool) (console, error) {
	in, err1 := syscall.GetStdHandle(syscall.STD_INPUT_HANDLE)
	out, err2 := syscall.GetStdHandle(syscall.STD_OUTPUT_HANDLE)
	c := &winConsole{in: uintptr(in), out: uintptr(out), resumed: make(chan struct{}, 1), mouse: mouse}
	if err1 != nil || err2 != nil || syscall.GetConsoleMode(in, &c.inMode) != nil ||
		syscall.GetConsoleMode(out, &c.outMode) != nil {
		return nil, ErrNotTerminal
	}
	// a manual-reset event, set while suspended, that wakes a Read waiting for input
	ev, _, err := procCreateEvent.Call(0, 1, 0, 0)
	if ev == 0 {
		return nil, err
	}
	c.cancel = ev
	c.cp, _, _ = procGetOutputCP.Call()
	if err := c.raw(); err != nil {
		return nil, err
	}
	c.w, c.h, _ = c.Size()
	return c, nil
}

// raw sets the input and output modes and the UTF-8 code page the UI needs.
func (c *winConsole) raw() error {
	if err := setMode(c.in, inputMode(c.inMode, c.mouse)); err != nil {
		return err
	}
	// on: processed output 0x1, VT processing 0x4, no auto return 0x8
	if err := setMode(c.out, c.outMode|0x1|0x4|0x8); err != nil {
		_ = setMode(c.in, c.inMode)
		return err
	}
	_, _, _ = procSetOutputCP.Call(utf8CodePage)
	return nil
}

// inputMode is the console input mode the UI runs in, from the one the console had.
// Off: processed input 0x1, line 0x2, echo 0x4, VT input 0x200; on: window 0x8, extended 0x80. With the
// mouse: mouse records 0x10 and QuickEdit 0x40 off, which would keep left clicks for its own selection.
func inputMode(old uint32, mouse bool) uint32 {
	mode := old&^(0x1|0x2|0x4|0x10|0x200) | 0x8 | 0x80
	if mouse {
		mode = mode&^0x40 | 0x10
	}
	return mode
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
	n, err := c.readRecords(&recs)
	if err != nil {
		return nil, err
	}
	var keys []keyRecord
	var mice [][16]byte
	resized := false
	for _, rec := range recs[:n] {
		switch rec.Type {
		case keyEvent:
			keys = append(keys, toKeyRecord(rec.Data))
		case mouseEvent:
			mice = append(mice, rec.Data)
		case sizeEvent:
			resized = true
		}
	}
	evs := c.dec.decode(keys, pasteMore(keys, c.keyPending, func() { time.Sleep(pasteGrace) }))
	// Some terminals send no size records, so the size is checked after every read too.
	win, err := c.window()
	if w, h := int(win[2]-win[0])+1, int(win[3]-win[1])+1; err == nil && (resized || w != c.w || h != c.h) {
		c.w, c.h = w, h
		evs = append(evs, Event{Key: KeyResize, W: w, H: h})
	}
	for _, d := range mice {
		if ev, ok := toMouse(d, int(win[0]), int(win[1])); ok {
			evs = append(evs, ev)
		}
	}
	return evs, nil
}

// readRecords waits for input, parked while suspended, then reads what is queued. The wait and the
// read hold mu, so Suspend knows no read is under way once it holds mu.
func (c *winConsole) readRecords(recs *[recordsPerRead]inputRecord) (uint32, error) {
	handles := [2]uintptr{c.cancel, c.in} // the lowest signaled index wins: suspend before queued keys
	for {
		c.mu.Lock()
		w, _, err := procWaitMulti.Call(2, uintptr(unsafe.Pointer(&handles[0])), 0, syscall.INFINITE)
		switch w {
		case 1: // input is queued, so the read below returns at once
			var n uint32
			r, _, err := procReadInput.Call(c.in, uintptr(unsafe.Pointer(&recs[0])), recordsPerRead,
				uintptr(unsafe.Pointer(&n)))
			c.mu.Unlock()
			if r == 0 {
				return 0, err
			}
			return n, nil
		case 0: // suspended: wait for Resume, then look again
			c.mu.Unlock()
			<-c.resumed
		default:
			c.mu.Unlock()
			return 0, err
		}
	}
}

// Suspend parks the reader, leaves the full screen and gives the console its own modes back.
func (c *winConsole) Suspend() error {
	if r, _, err := procSetEvent.Call(c.cancel); r == 0 {
		return err
	}
	c.mu.Lock() // waits out a read under way; later reads see the event and park
	_, werr := c.Write([]byte(leaveExtra + leaveAlt))
	c.mu.Unlock()
	return errors.Join(werr, c.Restore())
}

// Resume sets the UI modes again, enters the full screen and lets the reader go on.
func (c *winConsole) Resume() error {
	err := c.raw()
	if err == nil {
		_, err = c.Write([]byte(enterSeq(c.mouse)))
	}
	if r, _, rerr := procResetEvent.Call(c.cancel); r == 0 {
		err = errors.Join(err, rerr)
	}
	select {
	case c.resumed <- struct{}{}: // a token left unused only costs a parked reader one more look
	default:
	}
	return err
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
	win, err := c.window()
	return int(win[2]-win[0]) + 1, int(win[3]-win[1]) + 1, err
}

// window is the visible part of the buffer: left, top, right, bottom. It writes nothing: Size is also called
// from the loop while Read runs.
func (c *winConsole) window() ([4]int16, error) {
	var info consoleInfo
	if r, _, e := procBufferInfo.Call(c.out, uintptr(unsafe.Pointer(&info))); r == 0 {
		return [4]int16{}, e
	}
	return info.Window, nil
}

func (c *winConsole) Write(p []byte) (int, error) { return os.Stdout.Write(p) }

// Restore puts back the modes and code page the console had.
func (c *winConsole) Restore() error {
	_, _, _ = procSetOutputCP.Call(c.cp)
	return errors.Join(setMode(c.in, c.inMode), setMode(c.out, c.outMode))
}
