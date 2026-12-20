package tui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func TestParseCommandFrontmatterEdges(t *testing.T) {
	if it := parseCommand("x", "---\n---\nBody"); it.Desc != "" || it.Prompt != "Body" {
		t.Fatalf("empty frontmatter: %+v", it)
	}
	if it := parseCommand("x", "--- \ndescription: d\n---  \nbody"); it.Desc != "d" || it.Prompt != "body" {
		t.Fatalf("delimiters with trailing spaces: %+v", it)
	}
}

func TestLoadCommandsUnreadableFile(t *testing.T) {
	home := t.TempDir()
	writeCmd(t, home, "ok.md", "fine")
	writeCmd(t, home, "locked.md", "secret")
	p := filepath.Join(home, ".clicoder", "commands", "locked.md")
	must(t, os.Chmod(p, 0))
	defer func() { _ = os.Chmod(p, 0o644) }()
	if _, err := os.ReadFile(p); err == nil {
		t.Skip("cannot make a file unreadable here (Windows or root)")
	}
	if got := loadCommands("", home); !slices.Equal(names(got), []string{"ok"}) {
		t.Fatal(names(got))
	}
}

func gitRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	root := t.TempDir()
	must(t, exec.Command("git", "-C", root, "init", "-q").Run())
	return root
}

func TestListFilesGitSubfolder(t *testing.T) {
	root := gitRepo(t)
	touch(t, root, "a.go", "sub/b.go", "sub/ignored.txt")
	must(t, os.WriteFile(filepath.Join(root, ".gitignore"), []byte("ignored.txt\n"), 0o644))
	if got := listFiles(context.Background(), filepath.Join(root, "sub")); !slices.Equal(got, []string{"b.go"}) {
		t.Fatal("a repo subfolder uses git too:", got)
	}
}

func TestGitFilesCap(t *testing.T) {
	root := gitRepo(t)
	touch(t, root, "a", "b", "c", "d", "e")
	if got := gitFiles(context.Background(), root, 3); len(got) != 3 {
		t.Fatal(got)
	}
}
