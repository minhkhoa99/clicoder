package tui

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

func toolEv(id, name, in string) AgentEvent {
	return AgentEvent{Kind: AgentTool, ID: id, Tool: name, Input: json.RawMessage(in)}
}

func endEv(id, out string, isErr bool) AgentEvent {
	return AgentEvent{Kind: AgentToolEnd, ID: id, Text: out, Err: isErr}
}

func lastRows(s State) []string { return texts(transcriptRows(s, 60)) }

func TestToolBlockDone(t *testing.T) {
	s := OnAgent(stBusy(), toolEv("t1", "read", `{"path":"a.go"}`), t0)
	if rows := lastRows(s); rows[len(rows)-1] != "  ▸ Read a.go" {
		t.Fatalf("%q", rows)
	}
	s = OnAgent(s, endEv("t1", "1 x", false), t0)
	rows := transcriptRows(s, 60)
	last := rows[len(rows)-1]
	if got := strings.TrimRight(lineText(last), " "); got != "  ▸ Read a.go ✓" || spanOf(t, last, "✓").St.FG != colGreen {
		t.Fatalf("%q", got)
	}
	s = OnAgent(s, toolEv("t2", "shell", `{"command":"false"}`), t0)
	s = OnAgent(s, endEv("t2", "exit 1", true), t0)
	rows = transcriptRows(s, 60)
	if spanOf(t, rows[len(rows)-1], "✗").St.FG != colRed {
		t.Fatal("failed call: red ✗")
	}
}

func TestEditBlockOpenWithDiff(t *testing.T) {
	ev := toolEv("e1", "edit", `{"path":"f.txt","old":"b","new":"c"}`)
	ev.Before, ev.After, ev.Preview = "a\nb\n", "a\nc\n", true
	s := OnAgent(stBusy(), ev, t0)
	rows := transcriptRows(s, 60)
	got := texts(rows)
	n := len(got)
	if got[n-4] != "  ▾ Edit f.txt" || got[n-2] != "      2 - b" || got[n-1] != "      2 + c" {
		t.Fatalf("%q", got)
	}
	if spanOf(t, rows[n-2], "b").St.FG != colRed || spanOf(t, rows[n-1], "c").St.FG != colGreen {
		t.Fatal("colors")
	}
	s = OnAgent(s, endEv("e1", "old text not found in f.txt", true), t0)
	if got := lastRows(s); got[len(got)-1] != "      old text not found in f.txt" {
		t.Fatalf("failed edit shows its error under the diff: %q", got)
	}
}

func TestCtrlO(t *testing.T) {
	s := stBusy()
	for _, id := range []string{"a", "b", "c"} {
		s = OnAgent(s, toolEv(id, "read", `{"path":"`+id+`"}`), t0)
		s = OnAgent(s, endEv(id, "out "+id, false), t0)
	}
	open := func(s State) string {
		var b strings.Builder
		for _, e := range s.Log {
			if e.Kind == EntryTool {
				b.WriteString(strconv.FormatBool(e.Open)[:1])
			}
		}
		return b.String()
	}
	ctrlO := Event{Key: KeyRune, Rune: 'o', Mod: ModCtrl}
	for _, want := range []string{"fft", "ttt", "fff"} {
		s, _ = Update(s, ctrlO, t0)
		if open(s) != want {
			t.Fatalf("%s, want %s", open(s), want)
		}
	}
	s, _ = Update(s, ctrlO, t0)
	if rows := lastRows(s); rows[len(rows)-1] != "      out c" {
		t.Fatalf("open shows the output: %q", rows)
	}
	s.Ask = &Ask{Tool: "Bash"}
	if s2, _ := Update(s, ctrlO, t0.Add(askGrace)); open(s2) != open(s) {
		t.Fatal("ctrl+o waits while an ask is open")
	}
}

func TestToolOutputCut(t *testing.T) {
	s := OnAgent(stBusy(), toolEv("t1", "shell", `{"command":"seq 250"}`), t0)
	s = OnAgent(s, endEv("t1", strings.TrimSuffix(numbered(250), "\n"), false), t0)
	s.Log[len(s.Log)-1].Open = true
	rows := lastRows(s)
	if rows[len(rows)-1] != "      … 50 more lines" || rows[len(rows)-2] != "      200" {
		t.Fatalf("%q", rows[len(rows)-3:])
	}
}

func TestToolEndUnknownID(t *testing.T) {
	s := OnAgent(stBusy(), toolEv("t1", "read", `{"path":"a.go"}`), t0)
	if s2 := OnAgent(s, endEv("zz", "x", false), t0); s2.Log[len(s2.Log)-1] != s.Log[len(s.Log)-1] {
		t.Fatal("an unknown id changes nothing")
	}
}
