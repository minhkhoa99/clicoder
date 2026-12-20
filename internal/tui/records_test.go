package tui

import (
	"slices"
	"testing"
)

func TestRecordsKeys(t *testing.T) {
	recs := []keyRecord{
		{Down: true, VK: 0x0D, Char: '\r', Ctrl: 0x10},         // Shift+Enter
		{Down: true, VK: 0x43, Char: 0x03, Ctrl: 0x08},         // Ctrl+C
		{Down: true, VK: 0xE7, Char: 'ệ'},                      // VK_PACKET from an IME (Unikey)
		{Down: false, VK: 0x41, Char: 'a'},                     // key up: ignored
		{Down: true, VK: 0x25},                                 // Left
		{Down: true, Char: 0xD83D}, {Down: true, Char: 0xDE00}, // surrogate pair
	}
	want := []Event{
		{Key: KeyEnter, Mod: ModShift},
		{Key: KeyRune, Rune: 'c', Mod: ModCtrl},
		{Key: KeyRune, Rune: 'ệ'},
		{Key: KeyLeft},
		{Key: KeyRune, Rune: '😀'},
	}
	if got := fromRecords(recs, false); !slices.Equal(got, want) {
		t.Fatalf("%+v", got)
	}
}

func TestRecordsPasteEnter(t *testing.T) {
	recs := []keyRecord{{Down: true, Char: 'a'}, {Down: true, VK: 0x0D, Char: '\r'}, {Down: true, Char: 'b'}}
	got := fromRecords(recs, false)
	if len(got) != 3 || got[1] != (Event{Key: KeyPaste, Text: "\n"}) {
		t.Fatalf("%+v", got)
	}
	last := fromRecords([]keyRecord{{Down: true, VK: 0x0D, Char: '\r'}}, true)
	if last[0].Key != KeyPaste {
		t.Fatal("Enter with more queued must be a pasted newline")
	}
	if one := fromRecords([]keyRecord{{Down: true, VK: 0x0D, Char: '\r'}}, false); one[0].Key != KeyEnter {
		t.Fatal("a typed Enter must stay Enter")
	}
}

func TestRecordsAltGr(t *testing.T) { // Right Alt + Left Ctrl typing '@' is a rune, not Ctrl+@
	got := fromRecords([]keyRecord{{Down: true, VK: 0x51, Char: '@', Ctrl: 0x01 | 0x08}}, false)
	if len(got) != 1 || got[0] != (Event{Key: KeyRune, Rune: '@'}) {
		t.Fatal(got)
	}
}

func TestRecordsCtrlBackspace(t *testing.T) {
	got := fromRecords([]keyRecord{{Down: true, VK: 0x08, Char: 0x7f, Ctrl: 0x08}}, false)
	if len(got) != 1 || got[0] != (Event{Key: KeyBackspace, Mod: ModCtrl}) {
		t.Fatal(got)
	}
}

func TestToKeyRecord(t *testing.T) {
	// bKeyDown=1, repeat=1, VK=0x0D, scan=0x1C, uChar='\r', ctrl=SHIFT
	data := [16]byte{1, 0, 0, 0, 1, 0, 0x0D, 0, 0x1C, 0, '\r', 0, 0x10, 0, 0, 0}
	if got := toKeyRecord(data); got != (keyRecord{Down: true, Repeat: 1, VK: 0x0D, Char: '\r', Ctrl: 0x10}) {
		t.Fatalf("%+v", got)
	}
}

func TestFromRecordsPasteTab(t *testing.T) {
	recs := []keyRecord{{Down: true, Char: 'a'}, {Down: true, VK: 0x09, Char: '\t'}, {Down: true, Char: 'b'}}
	got := fromRecords(recs, false)
	if len(got) != 3 || got[1] != (Event{Key: KeyPaste, Text: "\t"}) {
		t.Fatalf("%+v", got)
	}
	if one := fromRecords([]keyRecord{{Down: true, VK: 0x09, Char: '\t'}}, false); one[0].Key != KeyTab {
		t.Fatal("typed Tab became paste", one)
	}
}

func TestPasteMoreWaitsAfterEnter(t *testing.T) {
	enter := []keyRecord{{Down: true, Char: 'a'}, {Down: true, VK: 0x0D, Char: '\r'}, {VK: 0x0D, Char: '\r'}}
	calls, paused := 0, false
	peek := func() bool { calls++; return calls > 1 }
	if !pasteMore(enter, peek, func() { paused = true }) || !paused {
		t.Fatal("rest of a paste arriving just after Enter not seen")
	}
	paused = false
	if pasteMore([]keyRecord{{Down: true, Char: 'a'}}, func() bool { return false }, func() { paused = true }) || paused {
		t.Fatal("waited although the last key is not Enter")
	}
	if pasteMore(enter, func() bool { return false }, func() {}) {
		t.Fatal("a typed Enter counted as paste")
	}
}

func TestRecDecoderSurrogateAcrossReads(t *testing.T) {
	var d recDecoder
	first := d.decode([]keyRecord{{Down: true, Char: 'x'}, {Down: true, Char: 0xD83D}}, false)
	second := d.decode([]keyRecord{{Down: true, Char: 0xDE00}, {Down: true, Char: 'y'}}, false)
	if len(first) != 1 || len(second) != 2 || second[0].Rune != '😀' || second[1].Rune != 'y' {
		t.Fatalf("%+v %+v", first, second)
	}
	if lone := d.decode([]keyRecord{{Down: true, Char: 0xDE00}, {Down: true, Char: 'z'}}, false); len(lone) != 1 ||
		lone[0].Rune != 'z' {
		t.Fatalf("lone low surrogate: %+v", lone)
	}
}

func TestFromRecordsRepeatCount(t *testing.T) {
	got := fromRecords([]keyRecord{{Down: true, Char: 'a', Repeat: 3}, {Down: true, VK: 0x08, Repeat: 2}}, false)
	if len(got) != 5 || got[2].Rune != 'a' || got[4].Key != KeyBackspace {
		t.Fatalf("%+v", got)
	}
}

func TestFromRecordsAltNumpad(t *testing.T) {
	recs := []keyRecord{{Down: true, VK: 0x12, Ctrl: 0x02}, {Down: true, VK: 0x60, Ctrl: 0x02}, {VK: 0x12, Char: 0xE9}}
	if got := fromRecords(recs, false); len(got) != 1 || got[0] != (Event{Key: KeyRune, Rune: 'é'}) {
		t.Fatalf("%+v", got)
	}
}
