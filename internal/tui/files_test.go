package tui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func touch(t *testing.T, root string, paths ...string) {
	t.Helper()
	for _, p := range paths {
		full := filepath.Join(root, filepath.FromSlash(p))
		must(t, os.MkdirAll(filepath.Dir(full), 0o755))
		must(t, os.WriteFile(full, nil, 0o644))
	}
}

func TestListFilesWalk(t *testing.T) {
	root := t.TempDir()
	touch(t, root, "a.go", "sub/b.go", "node_modules/x.js", ".git/HEAD", ".venv/y", ".clicoder/commands/z.md")
	if got := listFiles(context.Background(), root); !slices.Equal(got, []string{"a.go", "sub/b.go"}) {
		t.Fatal(got)
	}
	if got := listFiles(context.Background(), filepath.Join(root, "missing")); got != nil {
		t.Fatal(got)
	}
}

func TestListFilesCap(t *testing.T) {
	root := t.TempDir()
	touch(t, root, "a", "b", "c", "d", "e")
	if got := walkFiles(root, 3); len(got) != 3 {
		t.Fatal(got)
	}
}

func TestListFilesGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	root := t.TempDir()
	must(t, exec.Command("git", "-C", root, "init", "-q").Run())
	touch(t, root, "a.go", "ignored.txt", "sub/b.go")
	must(t, os.WriteFile(filepath.Join(root, ".gitignore"), []byte("ignored.txt\n"), 0o644))
	got := listFiles(context.Background(), root)
	if !slices.Equal(got, []string{".gitignore", "a.go", "sub/b.go"}) {
		t.Fatal(got)
	}
}
