package tui

import (
	"strconv"
	"strings"
	"testing"
)

// A read with no events (a mouse move on Windows) does not wake the loop.
func TestReaderSkipsEmptyReads(t *testing.T) {
	c := newFake()
	c.send()
	c.send(key(KeyEnter, 0))
	close(c.evs)
	out := make(chan readResult, 4)
	(&loop{c: c}).read(out)
	if len(out) != 2 || len((<-out).evs) != 1 || (<-out).err == nil {
		t.Fatal("only the key and the end come through")
	}
}

// The mouse acts on the transcript only when nothing covers it.
func TestMouseIgnoredUnderOverlay(t *testing.T) {
	var log []Entry
	for range 100 {
		log = append(log, Entry{Kind: EntryUser, Text: "hi"})
	}
	s := chatSt(log)
	if got, _ := Update(s, Event{Key: KeyWheelUp}, t0); got.Follow {
		t.Fatal("the wheel scrolls the bare transcript")
	}
	s.Help = true
	if got, _ := Update(s, Event{Key: KeyWheelUp}, t0); got.Follow != s.Follow || got.Top != s.Top {
		t.Fatal("the wheel scrolled under /help")
	}
	s.Help, s.Confirm = false, []string{"x"}
	if got, _ := Update(s, Event{Key: KeyWheelUp}, t0); got.Follow != s.Follow || got.Top != s.Top {
		t.Fatal("the wheel scrolled under the undo panel")
	}
}

// Terminals without SGR mouse send X10 reports: "ESC [ M" and three bytes, each value + 32.
func TestDecodeX10Mouse(t *testing.T) {
	evs, rest := decodeVT([]byte("\x1b[M" + string([]byte{32, 33 + 4, 33 + 2}) + "\x1b[M" + string([]byte{35, 40, 40}) +
		"\x1b[M" + string([]byte{96, 33, 33}) + "a"))
	want := []Event{{Key: KeyClick, X: 4, Y: 2}, {Key: KeyWheelUp}, {Key: KeyRune, Rune: 'a'}}
	if len(rest) != 0 || len(evs) != 3 || evs[0] != want[0] || evs[1] != want[1] || evs[2] != want[2] {
		t.Fatalf("%+v %q", evs, rest)
	}
	if evs, rest = decodeVT([]byte("\x1b[M ")); len(evs) != 0 || len(rest) != 4 {
		t.Fatal("a split report waits for its tail", evs, rest)
	}
}

// In a "!" command "@" is no attachment, and PowerShell reads "@name" as splatting: the path goes in bare.
func TestAtInBangInsertsBarePath(t *testing.T) {
	s := withFiles(st(), []string{"internal/tui/app.go"})
	s, _ = typeIn(s, "!cat @app")
	s, _ = press(s, KeyTab, 0)
	if s.Input.Text() != "!cat internal/tui/app.go " || s.Pop.Kind != PopNone {
		t.Fatal(s.Input.Text())
	}
}

// The ask's own preview wins over the block's, which came before the hooks could change the input.
func TestAskUsesItsPreview(t *testing.T) {
	s := chatSt([]Entry{{Kind: EntryTool, Tool: "Write", ID: "t1", Diff: "+stale"}})
	s = OnAgent(s, AgentEvent{Kind: AgentAsk, Tool: "write", Preview: true, Before: "", After: "fresh\n"}, t0)
	if !strings.Contains(s.Ask.Diff, "fresh") || !strings.Contains(s.Log[0].Diff, "fresh") {
		t.Fatalf("%q %q", s.Ask.Diff, s.Log[0].Diff)
	}
}

// Big tool output in the keys is bounded by bytes, not only by count.
func TestRowCacheBoundedByBytes(t *testing.T) {
	big := strings.Repeat("x", 160_000)
	for i := range 300 {
		entryRows(Entry{Kind: EntryTool, Tool: "Read", Arg: strconv.Itoa(i), Done: true, Out: big}, 80, false)
	}
	rowCache.Lock()
	defer rowCache.Unlock()
	n := 0
	for k := range rowCache.m {
		n += len(k.E.Out)
	}
	if n > rowCacheBytes {
		t.Fatal(n)
	}
}
