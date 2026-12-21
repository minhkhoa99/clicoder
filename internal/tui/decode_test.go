package tui

import (
	"slices"
	"testing"
)

func TestDecodeKeys(t *testing.T) {
	cases := []struct {
		in   string
		want Event
	}{
		{"\r", Event{Key: KeyEnter}},
		{"\n", Event{Key: KeyRune, Rune: 'j', Mod: ModCtrl}},
		{"\x03", Event{Key: KeyRune, Rune: 'c', Mod: ModCtrl}},
		{"\x7f", Event{Key: KeyBackspace}},
		{"\t", Event{Key: KeyTab}},
		{"\x1b[Z", Event{Key: KeyTab, Mod: ModShift}},
		{"\x1b[A", Event{Key: KeyUp}},
		{"\x1bOB", Event{Key: KeyDown}},
		{"\x1b[1;5C", Event{Key: KeyRight, Mod: ModCtrl}},
		{"\x1b[3~", Event{Key: KeyDelete}},
		{"\x1b[H", Event{Key: KeyHome}},
		{"\x1b[4~", Event{Key: KeyEnd}},
		{"\x1b[5~", Event{Key: KeyPgUp}},
		{"\x1b[13;2u", Event{Key: KeyEnter, Mod: ModShift}},
		{"\x1b[99;5u", Event{Key: KeyRune, Rune: 'c', Mod: ModCtrl}},
		{"\x1b[27u", Event{Key: KeyEsc}},
		{"\x1bx", Event{Key: KeyRune, Rune: 'x', Mod: ModAlt}},
		{"ệ", Event{Key: KeyRune, Rune: 'ệ'}},
	}
	for _, c := range cases {
		evs, rest := decodeVT([]byte(c.in))
		if len(evs) != 1 || evs[0] != c.want || len(rest) != 0 {
			t.Errorf("%q: %+v rest %q", c.in, evs, rest)
		}
	}
}

func TestDecodePaste(t *testing.T) {
	evs, _ := decodeVT([]byte("\x1b[200~a\r\nb\x1b[201~x"))
	if len(evs) != 2 || evs[0].Key != KeyPaste || evs[0].Text != "a\nb" || evs[1].Rune != 'x' {
		t.Fatal(evs)
	}
}

func TestDecodeSplit(t *testing.T) {
	for _, in := range []string{"\x1b[1;5", "\xe1\xbb", "\x1b[200~abc", "\x1b"} {
		evs, rest := decodeVT([]byte(in))
		if len(evs) != 0 || string(rest) != in {
			t.Errorf("%q: %v %q", in, evs, rest)
		}
	}
}

func TestDecodeDropsUnknown(t *testing.T) {
	evs, rest := decodeVT([]byte("\x1b[<0;3;4ma\x1b[15~\xff")) // a mouse release, F5, a bad byte
	if len(evs) != 1 || evs[0].Rune != 'a' || len(rest) != 0 {
		t.Fatalf("%+v %q", evs, rest)
	}
}

func TestDecodeAltBackspace(t *testing.T) {
	evs, rest := decodeVT([]byte("\x1b\x7f"))
	if len(rest) != 0 || len(evs) != 1 || evs[0] != (Event{Key: KeyBackspace, Mod: ModAlt}) {
		t.Fatalf("%+v %q", evs, rest)
	}
}

func TestFlushEsc(t *testing.T) {
	cases := map[string][]Event{
		"\x1b":   {{Key: KeyEsc}},
		"\x1b[":  {{Key: KeyRune, Rune: '[', Mod: ModAlt}},
		"\x1bO":  {{Key: KeyRune, Rune: 'O', Mod: ModAlt}},
		"\x1b[1": {{Key: KeyRune, Rune: '[', Mod: ModAlt}, {Key: KeyRune, Rune: '1'}},
	}
	for in, want := range cases {
		if got := flushEsc([]byte(in)); !slices.Equal(got, want) {
			t.Errorf("%q: %+v", in, got)
		}
	}
}
