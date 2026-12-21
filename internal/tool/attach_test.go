package tool

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func attachRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte("x\ny\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

const aBlock = "\n\n<file path=\"a.go\">\n1\tx\n2\ty\n</file>"

func TestAttachFile(t *testing.T) {
	got := Attach(context.Background(), attachRoot(t), "look @a.go")
	if got != "look @a.go"+aBlock {
		t.Fatalf("%q", got)
	}
}

func TestAttachTrailingPunct(t *testing.T) {
	got := Attach(context.Background(), attachRoot(t), "see @a.go.")
	if got != "see @a.go."+aBlock {
		t.Fatalf("%q", got)
	}
}

func TestAttachDir(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "d", "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "d", "x.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	got := Attach(context.Background(), root, "@d")
	if got != "@d\n\n<dir path=\"d\">\nsub/\nx.txt\n</dir>" {
		t.Fatalf("%q", got)
	}
}

func TestAttachSkips(t *testing.T) {
	root := attachRoot(t)
	for _, in := range []string{"a@a.go", "@missing", "@../outside", "@", "x @ y"} {
		if got := Attach(context.Background(), root, in); got != in {
			t.Errorf("%q -> %q", in, got)
		}
	}
}

func TestAttachOnce(t *testing.T) {
	got := Attach(context.Background(), attachRoot(t), "@a.go and @a.go")
	if got != "@a.go and @a.go"+aBlock {
		t.Fatalf("%q", got)
	}
}

func TestAttachCut(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "big.txt"), []byte(strings.Repeat("l\n", 500)), 0o644); err != nil {
		t.Fatal(err)
	}
	got := Attach(context.Background(), root, "@big.txt")
	if !strings.Contains(got, "\n180\tl\n[more lines: use offset 181]\n</file>") || strings.Contains(got, "181\tl") {
		t.Fatalf("%q", got[len(got)-80:])
	}
}
