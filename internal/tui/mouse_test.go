package tui

import (
	"encoding/binary"
	"testing"
)

func TestDecodeSGRMouse(t *testing.T) {
	cases := []struct {
		in   string
		want []Event
	}{
		{"\x1b[<64;10;5M", []Event{{Key: KeyWheelUp, X: 9, Y: 4}}},
		{"\x1b[<65;1;1M", []Event{{Key: KeyWheelDown}}},
		{"\x1b[<0;3;2M", []Event{{Key: KeyClick, X: 2, Y: 1}}},
		{"\x1b[<4;3;2M", []Event{{Key: KeyClick, X: 2, Y: 1}}}, // shift held
		{"\x1b[<0;3;2m", nil},  // release
		{"\x1b[<35;3;2M", nil}, // motion
		{"\x1b[<2;3;2M", nil},  // right button
		{"\x1b[<0;3;2Mx", []Event{{Key: KeyClick, X: 2, Y: 1}, {Key: KeyRune, Rune: 'x'}}},
	}
	for _, c := range cases {
		evs, rest := decodeVT([]byte(c.in))
		if len(rest) != 0 || len(evs) != len(c.want) {
			t.Fatalf("%q: %+v rest %q", c.in, evs, rest)
		}
		for i := range evs {
			if evs[i] != c.want[i] {
				t.Fatalf("%q: %+v", c.in, evs)
			}
		}
	}
}

// mouseRec is a MOUSE_EVENT_RECORD: position, button state, control keys, flags.
func mouseRec(x, y int16, buttons, flags uint32) [16]byte {
	var d [16]byte
	binary.LittleEndian.PutUint16(d[0:], uint16(x))
	binary.LittleEndian.PutUint16(d[2:], uint16(y))
	binary.LittleEndian.PutUint32(d[4:], buttons)
	binary.LittleEndian.PutUint32(d[12:], flags)
	return d
}

func TestToMouse(t *testing.T) {
	up := uint32(120) << 16
	down := uint32(0xff88) << 16 // -120
	cases := []struct {
		d    [16]byte
		want Event
		ok   bool
	}{
		{mouseRec(5, 40, up, 4), Event{Key: KeyWheelUp, X: 3, Y: 10}, true},
		{mouseRec(5, 40, down, 4), Event{Key: KeyWheelDown, X: 3, Y: 10}, true},
		{mouseRec(5, 40, 1, 0), Event{Key: KeyClick, X: 3, Y: 10}, true},
		{mouseRec(5, 40, 1, 1), Event{}, false}, // moved
		{mouseRec(5, 40, 1, 2), Event{}, false}, // double click
		{mouseRec(5, 40, 0, 0), Event{}, false}, // release
		{mouseRec(5, 40, 2, 0), Event{}, false}, // right button
	}
	for i, c := range cases {
		if got, ok := toMouse(c.d, 2, 30); ok != c.ok || got != c.want {
			t.Fatalf("%d: %+v %v", i, got, ok)
		}
	}
}

func TestEnterSeq(t *testing.T) {
	if enterSeq(false) != enterAlt+enterExtra || enterSeq(true) != enterAlt+enterExtra+mouseOn {
		t.Fatal(enterSeq(true))
	}
}
