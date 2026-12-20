package session

import (
	"clicoder/internal/model"
	"path/filepath"
	"testing"
)

func TestGitEventRoundTripNotReplayed(t *testing.T) {
	dir := t.TempDir()
	w, err := Open(dir, "s1")
	if err != nil {
		t.Fatal(err)
	}
	g := &model.GitState{Head: "abc", Patch: []byte("+x\n")}
	if err := w.Append(Event{Kind: KindGit, At: at, Git: g}); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	evs, err := Read(filepath.Join(dir, "s1.jsonl"))
	if err != nil || len(evs) != 1 || evs[0].Git == nil || string(evs[0].Git.Patch) != "+x\n" {
		t.Fatalf("events %+v, err %v", evs, err)
	}
	if len(Derive(evs)) != 0 || LoggedCount(evs) != 0 {
		t.Fatal("git state must not be model-visible")
	}
}
