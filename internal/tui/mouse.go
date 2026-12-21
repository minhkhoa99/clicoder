package tui

import (
	"encoding/binary"
	"strconv"
	"strings"
)

// enterSeq is what run and Resume write to take the terminal over, mouse reports included when asked.
func enterSeq(mouse bool) string {
	if mouse {
		return enterAlt + enterExtra + mouseOn
	}
	return enterAlt + enterExtra
}

// sgrMouse decodes the "b;x;y" of an SGR mouse report "ESC [ < b ; x ; y M": a left press or a wheel step.
// Releases ('m'), motion and other buttons are dropped.
func sgrMouse(params string, final byte) Event {
	p := strings.Split(params, ";")
	if len(p) != 3 || final != 'M' {
		return Event{}
	}
	b, err1 := strconv.Atoi(p[0])
	x, err2 := strconv.Atoi(p[1])
	y, err3 := strconv.Atoi(p[2])
	if err1 != nil || err2 != nil || err3 != nil {
		return Event{}
	}
	return mouseAt(b, x, y)
}

// x10Mouse decodes an X10 mouse report "ESC [ M b x y", each byte its value + 32, from a terminal without
// SGR reports; 0 bytes used while it is incomplete. A release (b 3) is dropped like an SGR one.
func x10Mouse(b []byte) (Event, int, bool) {
	if len(b) < 6 {
		return Event{}, 0, false
	}
	ev := mouseAt(int(b[3])-32, int(b[4])-32, int(b[5])-32)
	return ev, 6, ev.Key != KeyNone
}

// mouseAt is button b at the 1-based cell x, y: a left press or a wheel step, else KeyNone. Shift, Alt and
// Ctrl (bits 4, 8, 16) are ignored.
func mouseAt(b, x, y int) Event {
	k := map[int]Key{0: KeyClick, 64: KeyWheelUp, 65: KeyWheelDown}[b&^(4|8|16)]
	if k == KeyNone {
		return Event{}
	}
	return Event{Key: k, X: max(x-1, 0), Y: max(y-1, 0)}
}

// toMouse decodes a Windows MOUSE_EVENT_RECORD: a wheel step, or the left button going down. Its position
// counts from the buffer's origin; left and top are the window's, so the event counts from the window.
func toMouse(d [16]byte, left, top int) (Event, bool) {
	x := int(int16(binary.LittleEndian.Uint16(d[0:]))) - left
	y := int(int16(binary.LittleEndian.Uint16(d[2:]))) - top
	buttons := binary.LittleEndian.Uint32(d[4:])
	switch flags := binary.LittleEndian.Uint32(d[12:]); {
	case flags == 4 && int16(buttons>>16) > 0: // MOUSE_WHEELED; the high word is the signed step
		return Event{Key: KeyWheelUp, X: x, Y: y}, true
	case flags == 4 && int16(buttons>>16) < 0:
		return Event{Key: KeyWheelDown, X: x, Y: y}, true
	case flags == 0 && buttons == 1: // a press, not a move or a double click
		return Event{Key: KeyClick, X: x, Y: y}, true
	}
	return Event{}, false
}
