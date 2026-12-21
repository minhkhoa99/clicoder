package tui

import (
	"encoding/binary"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

var procWriteInput = kernel32.NewProc("WriteConsoleInputW")

// openCon opens the process's console buffer by name (CONIN$, CONOUT$), whatever stdin and stdout are.
func openCon(t *testing.T, name string) uintptr {
	t.Helper()
	p, _ := syscall.UTF16PtrFromString(name)
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Skip("no console:", err)
	}
	return uintptr(h)
}

// typeKey queues a key-down record for r on the console input.
func typeKey(t *testing.T, in uintptr, r rune) {
	t.Helper()
	rec := inputRecord{Type: keyEvent}
	binary.LittleEndian.PutUint32(rec.Data[0:], 1)
	binary.LittleEndian.PutUint16(rec.Data[4:], 1)
	binary.LittleEndian.PutUint16(rec.Data[6:], uint16(r-'a'+'A'))
	binary.LittleEndian.PutUint16(rec.Data[10:], uint16(r))
	var n uint32
	if ok, _, err := procWriteInput.Call(in, uintptr(unsafe.Pointer(&rec)), 1, uintptr(unsafe.Pointer(&n))); ok == 0 {
		t.Fatal(err)
	}
}

// testConsole is the process's console in raw mode, restored when the test ends.
func testConsole(t *testing.T) *winConsole {
	t.Helper()
	c := &winConsole{in: openCon(t, "CONIN$"), out: openCon(t, "CONOUT$"), resumed: make(chan struct{}, 1)}
	if syscall.GetConsoleMode(syscall.Handle(c.in), &c.inMode) != nil {
		t.Skip("CONIN$ is not a console")
	}
	must(t, syscall.GetConsoleMode(syscall.Handle(c.out), &c.outMode))
	ev, _, err := procCreateEvent.Call(0, 1, 0, 0)
	if ev == 0 {
		t.Fatal(err)
	}
	c.cancel, c.cp = ev, utf8CodePage
	must(t, c.raw())
	c.w, c.h, _ = c.Size()
	t.Cleanup(func() {
		_, _, _ = procSetEvent.Call(c.cancel) // park this test's reader for good: it must not read later tests' keys
		must(t, c.Restore())
	})
	return c
}

// readEvents reads c in the background and hands over one event at a time.
func readEvents(c *winConsole) <-chan Event {
	got := make(chan Event)
	go func() {
		for {
			evs, err := c.Read()
			if err != nil {
				return
			}
			for _, e := range evs {
				got <- e
			}
		}
	}()
	return got
}

// TestSuspendedReaderLeavesKeys: a reader that comes back for more while suspended, with keys queued
// for the editor, parks instead of reading them; they arrive after Resume.
func TestSuspendedReaderLeavesKeys(t *testing.T) {
	c := testConsole(t)
	got := readEvents(c)
	typeKey(t, c.in, 'a')
	time.Sleep(50 * time.Millisecond) // the reader now holds 'a' and waits to hand it over
	must(t, c.Suspend())
	typeKey(t, c.in, 'b') // typed in the editor
	if e := <-got; e.Rune != 'a' {
		t.Fatal(e)
	}
	select {
	case e := <-got:
		t.Fatal("read while suspended:", e)
	case <-time.After(200 * time.Millisecond):
	}
	must(t, c.Resume())
	select {
	case e := <-got:
		if e.Rune != 'b' {
			t.Fatal(e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the key typed while suspended was lost")
	}
}

// With the mouse on, QuickEdit must be off, or conhost keeps left clicks for its own selection.
func TestInputMode(t *testing.T) {
	const def = 0x1F7 // conhost's default input mode, QuickEdit 0x40 included
	on, off := inputMode(def, true), inputMode(def, false)
	if on&0x40 != 0 || on&0x10 == 0 || on&0x80 == 0 || on&0x7 != 0 {
		t.Fatalf("mouse on: %#x", on)
	}
	if off&0x40 == 0 || off&0x10 != 0 {
		t.Fatalf("mouse off keeps QuickEdit and asks for no mouse records: %#x", off)
	}
}
