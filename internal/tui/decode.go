package tui

import (
	"bytes"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	pasteStart = "\x1b[200~"
	pasteEnd   = "\x1b[201~"
)

// csiKeys are CSI and SS3 final bytes that name a key.
var csiKeys = map[byte]Key{'A': KeyUp, 'B': KeyDown, 'C': KeyRight, 'D': KeyLeft, 'H': KeyHome, 'F': KeyEnd}

// tildeKeys are the "ESC [ n ~" keys.
var tildeKeys = map[string]Key{
	"1": KeyHome, "7": KeyHome, "4": KeyEnd, "8": KeyEnd, "3": KeyDelete, "5": KeyPgUp, "6": KeyPgDn,
}

// decodeVT turns terminal input bytes into events. rest is an incomplete tail (a split
// sequence, rune or paste, or a lone ESC) to put before the next read.
func decodeVT(b []byte) (evs []Event, rest []byte) {
	for len(b) > 0 {
		ev, n, ok := decodeOne(b)
		if n == 0 {
			return evs, b
		}
		if ok {
			evs = append(evs, ev)
		}
		b = b[n:]
	}
	return evs, nil
}

// decodeOne decodes the event at the start of b: n bytes used, 0 when b is incomplete;
// ok is false for input that is dropped.
func decodeOne(b []byte) (Event, int, bool) {
	switch {
	case b[0] == 0x1b:
		return escape(b)
	case b[0] < 0x20 || b[0] == 0x7f:
		ev, ok := control(b[0])
		return ev, 1, ok
	case !utf8.FullRune(b):
		return Event{}, 0, false
	}
	r, size := utf8.DecodeRune(b)
	return Event{Key: KeyRune, Rune: r}, size, r != utf8.RuneError || size > 1
}

// control decodes one C0 byte: Enter, Tab, Backspace or Ctrl+letter.
func control(c byte) (Event, bool) {
	switch {
	case c == '\r':
		return Event{Key: KeyEnter}, true
	case c == '\t':
		return Event{Key: KeyTab}, true
	case c == 0x7f || c == 0x08:
		return Event{Key: KeyBackspace}, true
	case c >= 0x01 && c <= 0x1a:
		return Event{Key: KeyRune, Rune: rune('a' + c - 1), Mod: ModCtrl}, true
	}
	return Event{}, false
}

// escape decodes a sequence that starts with ESC.
func escape(b []byte) (Event, int, bool) {
	if len(b) < 2 {
		return Event{}, 0, false
	}
	switch b[1] {
	case '[':
		return csi(b)
	case 'O':
		if len(b) < 3 {
			return Event{}, 0, false
		}
		k, ok := csiKeys[b[2]]
		return Event{Key: k}, 3, ok
	}
	ev, n, ok := decodeOne(b[1:])
	if n == 0 || !ok || ev.Mod != 0 || (ev.Key != KeyRune && ev.Key != KeyBackspace) {
		return Event{Key: KeyEsc}, 1, true
	}
	ev.Mod = ModAlt
	return ev, 1 + n, true
}

// flushEsc turns input that starts with ESC and never completed into keys: a lone ESC is Esc,
// "ESC x" is Alt+x, and the bytes after are decoded as typed.
func flushEsc(b []byte) []Event {
	if len(b) < 2 || b[1] >= 0x80 {
		evs, _ := decodeVT(b[min(len(b), 1):])
		return append([]Event{{Key: KeyEsc}}, evs...)
	}
	evs, _ := decodeVT(b[2:])
	return append([]Event{{Key: KeyRune, Rune: rune(b[1]), Mod: ModAlt}}, evs...)
}

// csi decodes "ESC [ params final", including bracketed paste.
func csi(b []byte) (Event, int, bool) {
	i := 2
	for i < len(b) && (b[i] < 0x40 || b[i] > 0x7e) {
		i++
	}
	if i == len(b) {
		return Event{}, 0, false
	}
	if i == 2 && b[2] == 'M' {
		return x10Mouse(b)
	}
	params, final := string(b[2:i]), b[i]
	if final == '~' && params == "200" {
		return paste(b)
	}
	ev := csiEvent(params, final)
	return ev, i + 1, ev.Key != KeyNone
}

// csiEvent maps one complete CSI sequence to an event; KeyNone when it is not a key we use.
func csiEvent(params string, final byte) Event {
	p := strings.Split(params, ";")
	var mod Mod
	if len(p) > 1 {
		m, _ := strconv.Atoi(strings.Split(p[1], ":")[0])
		mod = Mod(m-1) & (ModShift | ModAlt | ModCtrl)
	}
	switch final {
	case '~':
		return Event{Key: tildeKeys[p[0]], Mod: mod}
	case 'Z':
		return Event{Key: KeyTab, Mod: ModShift}
	case 'u':
		return kittyKey(p[0], mod)
	}
	if strings.HasPrefix(params, "<") && (final == 'M' || final == 'm') {
		return sgrMouse(params[1:], final)
	}
	if k, ok := csiKeys[final]; ok && !strings.ContainsAny(params, "<?>") {
		return Event{Key: k, Mod: mod}
	}
	return Event{}
}

// kittyKey decodes the codepoint of a kitty keyboard protocol "CSI code;mods u" key.
func kittyKey(code string, mod Mod) Event {
	c, err := strconv.Atoi(strings.Split(code, ":")[0])
	switch {
	case err != nil || c >= 0xE000 && c <= 0xF8FF:
		return Event{}
	case c == 13:
		return Event{Key: KeyEnter, Mod: mod}
	case c == 27:
		return Event{Key: KeyEsc, Mod: mod}
	case c == 9:
		return Event{Key: KeyTab, Mod: mod}
	case c == 127:
		return Event{Key: KeyBackspace, Mod: mod}
	}
	r := rune(c)
	if mod&ModCtrl != 0 {
		r = unicode.ToLower(r)
	}
	return Event{Key: KeyRune, Rune: r, Mod: mod}
}

// paste decodes a bracketed paste; incomplete until the end mark arrives.
func paste(b []byte) (Event, int, bool) {
	end := bytes.Index(b[len(pasteStart):], []byte(pasteEnd))
	if end < 0 {
		return Event{}, 0, false
	}
	text := string(b[len(pasteStart) : len(pasteStart)+end])
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	return Event{Key: KeyPaste, Text: text}, len(pasteStart) + end + len(pasteEnd), true
}
