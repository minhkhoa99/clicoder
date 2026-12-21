package tool

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func snap(t *testing.T, root, name, in string) (string, bool, bool, bool, string) {
	t.Helper()
	fb, ok := Snapshot(root, name, json.RawMessage(in))
	return fb.Path, ok, fb.Existed, fb.Skipped, string(fb.Content)
}

func TestSnapshot(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	sparse(t, filepath.Join(root, "big.txt"), maxSnapshot+1)
	if err := os.Mkdir(filepath.Join(root, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	abs, _ := filepath.Abs(filepath.Join(root, "a.txt"))
	if p, ok, ex, sk, c := snap(t, root, "edit", `{"path":"a.txt","old":"o","new":"n"}`); !ok || !ex || sk ||
		c != "old" || p != abs {
		t.Fatal(p, ok, ex, sk, c)
	}
	if _, ok, ex, sk, _ := snap(t, root, "write", `{"path":"new.txt","content":"x"}`); !ok || ex || sk {
		t.Fatal("a missing file: not existed")
	}
	if _, ok, ex, sk, c := snap(t, root, "write", `{"path":"big.txt","content":"x"}`); !ok || !ex || !sk || c != "" {
		t.Fatal("over 1 MiB: skipped")
	}
	if _, ok, _, sk, _ := snap(t, root, "write", `{"path":"d","content":"x"}`); !ok || !sk {
		t.Fatal("a folder: skipped")
	}
	for _, c := range [][2]string{
		{"read", `{"path":"a.txt"}`},
		{"write", `{"path":"../x","content":"x"}`},
		{"edit", `{`},
	} {
		if _, ok, _, _, _ := snap(t, root, c[0], c[1]); ok {
			t.Fatal(c)
		}
	}
}

// .git is protected: a write there is refused, and /undo must not write there either.
func TestSnapshotProtected(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, ok, _, _, _ := snap(t, root, "write", `{"path":".git/config","content":"x"}`); ok {
		t.Fatal("no snapshot of a protected path")
	}
}

// A new file records the topmost folder the change makes, so /undo can take it away.
func TestSnapshotNewDir(t *testing.T) {
	root := t.TempDir()
	fb, ok := Snapshot(root, "write", json.RawMessage(`{"path":"a/b/c.txt","content":"x"}`))
	top, _ := filepath.Abs(filepath.Join(root, "a"))
	if !ok || fb.Existed || fb.Dir != top {
		t.Fatalf("%+v", fb)
	}
	fb, _ = Snapshot(root, "write", json.RawMessage(`{"path":"c.txt","content":"x"}`))
	if fb.Dir != "" {
		t.Fatal(fb.Dir)
	}
}

// A shell call that runs is marked: /undo cannot undo it.
func TestSnapshotShell(t *testing.T) {
	fb, ok := Snapshot(t.TempDir(), "shell", json.RawMessage(`{"command":"ls"}`))
	if !ok || !fb.Shell || fb.Path != "" {
		t.Fatalf("%+v", fb)
	}
}
