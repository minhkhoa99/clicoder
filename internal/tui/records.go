package tui

import (
	"encoding/binary"
	"unicode/utf16"
)

// vkKeys are the Windows virtual-key codes of the keys we use.
var vkKeys = map[uint16]Key{
	0x08: KeyBackspace, 0x09: KeyTab, 0x0D: KeyEnter, 0x1B: KeyEsc, 0x21: KeyPgUp, 0x22: KeyPgDn,
	0x23: KeyEnd, 0x24: KeyHome, 0x25: KeyLeft, 0x26: KeyUp, 0x27: KeyRight, 0x28: KeyDown, 0x2E: KeyDelete,
}

// pastedKeys are the unmodified keys that, with input queued after them, are pasted text.
var pastedKeys = map[Event]string{{Key: KeyEnter}: "\n", {Key: KeyTab}: "\t"}

// fromRecords decodes Windows key records. more says the console queue still had records after
// these. An unmodified Enter with input after it is a pasted newline, so a pasted block is not sent.
func fromRecords(recs []keyRecord, more bool) []Event {
	var evs []Event
	var high uint16
	for i, r := range recs {
		if !r.Down {
			continue
		}
		if utf16.IsSurrogate(rune(r.Char)) {
			if high == 0 {
				high = r.Char
				continue
			}
			evs = append(evs, Event{Key: KeyRune, Rune: utf16.DecodeRune(rune(high), rune(r.Char))})
			high = 0
			continue
		}
		ev, ok := fromRecord(r)
		if !ok {
			continue
		}
		if text, ok := pastedKeys[ev]; ok && (more || downAfter(recs, i)) {
			ev = Event{Key: KeyPaste, Text: text}
		}
		evs = append(evs, ev)
	}
	return evs
}

// fromRecord decodes one key-down record.
func fromRecord(r keyRecord) (Event, bool) {
	mod := recordMod(r.Ctrl)
	switch {
	case r.Char == 0x7f:
		return Event{Key: KeyBackspace, Mod: mod}, true
	case r.Char >= 0x20:
		if mod&ModAlt != 0 && mod&ModCtrl == 0 {
			return Event{Key: KeyRune, Rune: rune(r.Char), Mod: ModAlt}, true
		}
		return Event{Key: KeyRune, Rune: rune(r.Char)}, true
	}
	if k, ok := vkKeys[r.VK]; ok {
		return Event{Key: k, Mod: mod}, true
	}
	if r.Char >= 0x01 && r.Char <= 0x1a && mod&ModCtrl != 0 {
		return Event{Key: KeyRune, Rune: rune('a' + r.Char - 1), Mod: ModCtrl}, true
	}
	return Event{}, false
}

// recordMod maps dwControlKeyState bits to Mod.
func recordMod(ctrl uint32) Mod {
	var m Mod
	if ctrl&0x03 != 0 {
		m |= ModAlt
	}
	if ctrl&0x0C != 0 {
		m |= ModCtrl
	}
	if ctrl&0x10 != 0 {
		m |= ModShift
	}
	return m
}

// downAfter reports whether a key-down record follows recs[i].
func downAfter(recs []keyRecord, i int) bool {
	for _, r := range recs[i+1:] {
		if r.Down {
			return true
		}
	}
	return false
}

// toKeyRecord decodes the 16-byte KEY_EVENT_RECORD of a Windows INPUT_RECORD.
func toKeyRecord(d [16]byte) keyRecord {
	return keyRecord{
		Down: binary.LittleEndian.Uint32(d[0:]) != 0,
		VK:   binary.LittleEndian.Uint16(d[6:]),
		Char: binary.LittleEndian.Uint16(d[10:]),
		Ctrl: binary.LittleEndian.Uint32(d[12:]),
	}
}

// pasteMore reports whether input follows keys. A paste reaches the console in chunks, so when keys
// end on an Enter and nothing is queued yet, it pauses once and looks again before Enter can submit.
func pasteMore(keys []keyRecord, peek func() bool, pause func()) bool {
	if peek() {
		return true
	}
	for i := len(keys) - 1; i >= 0; i-- {
		if keys[i].Down {
			if keys[i].VK != 0x0D || recordMod(keys[i].Ctrl) != 0 {
				return false
			}
			pause()
			return peek()
		}
	}
	return false
}
