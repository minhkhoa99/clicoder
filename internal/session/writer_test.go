package session

import (
	"os"
	"path/filepath"
	"testing"
)

// A crash can leave a half-written last line; appending must not glue onto it.
func TestOpenAfterTruncatedTail(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "s.jsonl")
	if err := os.WriteFile(path, []byte(`{"kind":1}`+"\n"+`{"kind":2,"msg":{"ro`), 0o600); err != nil {
		t.Fatal(err)
	}
	w, err := Open(dir, "s")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Append(userEv("after crash")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	evs, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if last := evs[len(evs)-1]; last.Msg == nil || last.Msg.Blocks[0].Text != "after crash" {
		t.Fatalf("events %+v", evs)
	}
}

// Session logs hold full tool output; they must not be committed by accident.
func TestOpenIgnoresSessionsInGit(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sessions")
	w, err := Open(dir, "s")
	if err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	b, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil || string(b) != "*\n" {
		t.Fatalf(".gitignore %q err %v", b, err)
	}
}
