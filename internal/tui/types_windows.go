package tui

import "sync"

// winConsole is the Windows console: handles, the modes and code page to restore, the last size.
// cancel is an event set while suspended; mu is held by a read; resumed wakes a parked reader.
type winConsole struct {
	in, out         uintptr
	inMode, outMode uint32
	cp              uintptr
	w, h            int
	dec             recDecoder
	cancel          uintptr
	mu              sync.Mutex
	resumed         chan struct{}
	mouse           bool
	left, top       int // the window's origin in the buffer, from the last Size: mouse records count from 0,0
}

// inputRecord is a Windows INPUT_RECORD: an event type and a 16-byte union.
type inputRecord struct {
	Type uint16
	_    uint16
	Data [16]byte
}

// consoleInfo is a Windows CONSOLE_SCREEN_BUFFER_INFO.
type consoleInfo struct {
	Size   [2]int16
	Cursor [2]int16
	Attr   uint16
	Window [4]int16 // left, top, right, bottom
	Max    [2]int16
}
