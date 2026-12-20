package session

import (
	"clicoder/internal/model"
	"path/filepath"
	"testing"
)

func TestDeriveSkipsSubagentLink(t *testing.T) {
	evs := []Event{
		userEv("q"),
		{Kind: KindSubagent, At: at, Link: &Link{ID: "c1", Profile: "explore"}},
		assistantEv(model.Block{Kind: model.BlockText, Text: "a"}),
	}
	if got := Derive(evs); len(got) != 2 || LoggedCount(evs) != 2 {
		t.Fatalf("derived %d, logged %d", len(got), LoggedCount(evs))
	}
}

func TestTurnEndTestRoundTrip(t *testing.T) {
	dir := t.TempDir()
	w, err := Open(dir, "s1")
	if err != nil {
		t.Fatal(err)
	}
	st := &Start{Model: "m", Parent: "p1", Profile: "explore"}
	if err := w.Append(Event{Kind: KindStart, At: at, Start: st}); err != nil {
		t.Fatal(err)
	}
	end := &TurnEnd{Status: "done", Test: model.TestFail}
	if err := w.Append(Event{Kind: KindTurnEnd, At: at, Turn: end}); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	evs, err := Read(filepath.Join(dir, "s1.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if evs[1].Turn.Test != model.TestFail || evs[0].Start.Parent != "p1" || evs[0].Start.Profile != "explore" {
		t.Fatalf("round trip lost fields: %+v %+v", evs[0].Start, evs[1].Turn)
	}
}
