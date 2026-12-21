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
	p := filepath.Join(t.TempDir(), "sub", "a.bin")
	if err := Restore(model.FileBefore{Path: p, Content: []byte("\xff\x00a"), Existed: true}); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(p); err != nil || string(b) != "\xff\x00a" {
		t.Fatalf("%q %v", b, err)
	}
}

func TestRestoreRemoves(t *testing.T) {
	p := filepath.Join(t.TempDir(), "new.txt")
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for range 2 { // the second time it is already gone
		if err := Restore(model.FileBefore{Path: p}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

func TestRestoreSkipped(t *testing.T) {
	if err := Restore(model.FileBefore{Path: "x", Existed: true, Skipped: true}); !errors.Is(err, ErrNotKept) {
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
	if Changed(p, mt.Add(time.Minute)) {
		t.Fatal("not changed since")
	}
	if !Changed(p, mt.Add(-time.Minute)) {
		t.Fatal("changed after since")
	}
	if !Changed(filepath.Join(filepath.Dir(p), "gone"), mt) {
		t.Fatal("a missing file changed")
	}
}
