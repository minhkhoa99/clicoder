package config

import (
	"os"
	"path/filepath"
	"testing"
)

// A symlinked config.json (dotfiles) stays a link: Save writes the file it points at.
func TestSaveKeepsSymlink(t *testing.T) {
	home, dots := t.TempDir(), t.TempDir()
	target := filepath.Join(dots, "config.json")
	if err := os.WriteFile(target, []byte(`{"x":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".clicoder"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, FilePath(home)); err != nil {
		t.Skip("no symlinks here:", err)
	}
	if err := Save(home, func(f *File) { f.Model = "m" }); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(FilePath(home)); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the link was replaced by a file")
	}
	if f, _ := ReadFile(home); f.Model != "m" {
		t.Fatal(f)
	}
}
