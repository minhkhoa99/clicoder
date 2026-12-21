package tool

import (
	"clicoder/internal/model"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRestoreWrites(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "sub", "a.bin")
	if err := Restore(root, model.FileBefore{Path: p, Content: []byte("\xff\x00a"), Existed: true}); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(p); err != nil || string(b) != "\xff\x00a" {
		t.Fatalf("%q %v", b, err)
	}
}

func TestRestoreRemoves(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "new.txt")
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for range 2 { // the second time it is already gone
		if err := Restore(root, model.FileBefore{Path: p}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

func TestRestoreSkipped(t *testing.T) {
	root := t.TempDir()
	fb := model.FileBefore{Path: filepath.Join(root, "x"), Existed: true, Skipped: true}
	if err := Restore(root, fb); !errors.Is(err, ErrNotKept) {
		t.Fatal(err)
	}
}

func TestChanged(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	mt := time.Now().Add(-time.Hour)
	if err := os.Chtimes(p, mt, mt); err != nil {
		t.Fatal(err)
	}
	was := model.FileBefore{Path: p, Existed: true}
	if Changed(was, mt.Add(time.Minute)) {
		t.Fatal("not changed since")
	}
	if !Changed(was, mt.Add(-time.Minute)) {
		t.Fatal("changed after since")
	}
	gone := filepath.Join(filepath.Dir(p), "gone")
	if !Changed(model.FileBefore{Path: gone, Existed: true}, mt) {
		t.Fatal("a file that existed and is gone changed")
	}
	if Changed(model.FileBefore{Path: gone}, mt) {
		t.Fatal("a file that never existed and still does not is unchanged")
	}
}

// Folders the change created go with the file, up to the one it recorded; folders that hold anything stay.
func TestRestoreRemovesNewDirs(t *testing.T) {
	root := t.TempDir()
	top := filepath.Join(root, "a")
	p := filepath.Join(top, "b", "new.txt")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Restore(root, model.FileBefore{Path: p, Dir: top}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(top); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the created folders stay", err)
	}
	keep := filepath.Join(root, "k", "keep.txt")
	p = filepath.Join(root, "k", "new.txt")
	for _, f := range []string{keep, p} {
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := Restore(root, model.FileBefore{Path: p, Dir: filepath.Dir(p)}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatal("a folder that holds a file stays", err)
	}
}

// A logged path outside the project, or in .git, is refused: logs come from disk.
func TestRestoreOutsideRoot(t *testing.T) {
	root := t.TempDir()
	out := filepath.Join(t.TempDir(), "x.txt")
	if err := Restore(root, model.FileBefore{Path: out, Existed: true, Content: []byte("x")}); err == nil {
		t.Fatal("restored outside the root")
	}
	if _, err := os.Stat(out); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	git := filepath.Join(root, ".git", "config")
	if err := Restore(root, model.FileBefore{Path: git, Existed: true, Content: []byte("x")}); err == nil {
		t.Fatal("restored into .git")
	}
	if err := Restore(root, model.FileBefore{Path: out, Dir: filepath.Dir(out)}); err == nil {
		t.Fatal("a folder outside the root")
	}
}
