package session

import (
	"clicoder/internal/model"
	"path/filepath"
	"reflect"
	"testing"
)

func textEv(text string) Event { return assistantEv(model.Block{Kind: model.BlockText, Text: text}) }

func rewindEv(turn int, paths ...string) Event {
	return Event{Kind: KindRewind, At: at, Rewind: &Rewind{Turn: turn, Paths: paths}}
}

func texts(ms []model.Message) []string {
	var out []string
	for _, m := range ms {
		for _, b := range m.Blocks {
			out = append(out, b.Text+b.ToolID)
		}
	}
	return out
}

func TestDeriveSkipsRewound(t *testing.T) {
	evs := []Event{
		userEv("u1"), textEv("a1"), endEv(at),
		userEv("u2"), systemEv("env"), assistantEv(toolUse("t1")), resultsEv("t1"), textEv("a2"), endEv(at),
		rewindEv(2),
	}
	if got := texts(Derive(evs)); !reflect.DeepEqual(got, []string{"u1", "a1"}) {
		t.Fatal(got)
	}
	if n := LoggedCount(evs); n != 2 {
		t.Fatal(n)
	}
}

func TestDeriveRewindsAddUp(t *testing.T) {
	evs := []Event{
		userEv("u1"), textEv("a1"), endEv(at), userEv("u2"), textEv("a2"), endEv(at),
		userEv("u3"), textEv("a3"), endEv(at), rewindEv(3), rewindEv(2),
	}
	if got := texts(Derive(evs)); !reflect.DeepEqual(got, []string{"u1", "a1"}) {
		t.Fatal(got)
	}
	evs = append(evs, userEv("u4"), textEv("a4"))
	if got := texts(Derive(evs)); !reflect.DeepEqual(got, []string{"u1", "a1", "u4", "a4"}) {
		t.Fatal(got)
	}
}

func TestFileBeforeRoundTrip(t *testing.T) {
	dir := t.TempDir()
	fb := &model.FileBefore{Path: "/p/a.bin", Content: []byte("\xff\x00a"), Existed: true}
	w, err := Open(dir, "s")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range []Event{{Kind: KindFileBefore, At: at, File: fb}, rewindEv(1, "/p/a.bin")} {
		if err := w.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := Read(filepath.Join(dir, "s.jsonl"))
	if err != nil || len(got) != 2 || !reflect.DeepEqual(got[0].File, fb) || got[1].Rewind.Paths[0] != "/p/a.bin" {
		t.Fatalf("%+v %v", got, err)
	}
	if len(Derive(got)) != 0 {
		t.Fatal("never replayed")
	}
}
