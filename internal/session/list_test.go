package session

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeLog(t *testing.T, dir, id string, evs ...Event) {
	t.Helper()
	w, err := Open(dir, id)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range evs {
		if err := w.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestListSkipsSubagentsNewestFirst(t *testing.T) {
	dir := t.TempDir()
	start := func(parent string, h int) Event {
		return Event{Kind: KindStart, At: at.Add(time.Duration(h) * time.Hour), Start: &Start{Model: "m", Parent: parent}}
	}
	writeLog(t, dir, "old", start("", 0), userEv("first task"))
	writeLog(t, dir, "new", start("", 1))
	writeLog(t, dir, "child", start("old", 2), userEv("sub"))
	if err := os.WriteFile(filepath.Join(dir, "junk.jsonl"), []byte("not json\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := List(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != "new" || got[1].ID != "old" || got[1].Task != "first task" || got[0].Task != "" {
		t.Errorf("List = %+v", got)
	}
}

func TestForkCopiesLog(t *testing.T) {
	dir := t.TempDir()
	writeLog(t, dir, "a", Event{Kind: KindStart, At: at, Start: &Start{Model: "m"}}, userEv("x"))
	nid, err := Fork(dir, "a")
	if err != nil {
		t.Fatal(err)
	}
	want, _ := os.ReadFile(filepath.Join(dir, "a.jsonl"))
	got, err := os.ReadFile(filepath.Join(dir, nid+".jsonl"))
	if err != nil || string(got) != string(want) {
		t.Errorf("fork %s: %v %q", nid, err, got)
	}
	if _, err := Fork(dir, "missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing: %v", err)
	}
}
