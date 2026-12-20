package tui

import "testing"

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
	evs, rest := decodeVT([]byte("\x1b[<0;3;4Ma\x1b[15~\xff"))
	if len(evs) != 1 || evs[0].Rune != 'a' || len(rest) != 0 {
		t.Fatalf("%+v %q", evs, rest)
	}
}
