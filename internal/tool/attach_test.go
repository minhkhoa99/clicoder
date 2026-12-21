package tool

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
	got, _ := Attach(context.Background(), attachRoot(t), "look @a.go")
	if got != "look @a.go"+aBlock {
		t.Fatalf("%q", got)
	}
}

func TestAttachTrailingPunct(t *testing.T) {
	got, _ := Attach(context.Background(), attachRoot(t), "see @a.go.")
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
	got, _ := Attach(context.Background(), root, "@d")
	if got != "@d\n\n<dir path=\"d\">\nsub/\nx.txt\n</dir>" {
		t.Fatalf("%q", got)
	}
}

func TestAttachSkips(t *testing.T) {
	root := attachRoot(t)
	for _, in := range []string{"a@a.go", "@missing", "@../outside", "@", "x @ y"} {
		if got, _ := Attach(context.Background(), root, in); got != in {
			t.Errorf("%q -> %q", in, got)
		}
	}
}

func TestAttachOnce(t *testing.T) {
	got, _ := Attach(context.Background(), attachRoot(t), "@a.go and @a.go")
	if got != "@a.go and @a.go"+aBlock {
		t.Fatalf("%q", got)
	}
}

func TestAttachCut(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "big.txt"), []byte(strings.Repeat("l\n", 500)), 0o644); err != nil {
		t.Fatal(err)
	}
	got, _ := Attach(context.Background(), root, "@big.txt")
	if !strings.Contains(got, "\n180\tl\n[more lines: use offset 181]\n</file>") || strings.Contains(got, "181\tl") {
		t.Fatalf("%q", got[len(got)-80:])
	}
}

// sparse makes a file of n bytes without writing them.
func sparse(t *testing.T, path string, n int64) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(f.Truncate(n), f.Close()); err != nil {
		t.Fatal(err)
	}
}

// Only "@" words are looked at: a plain word naming a huge file must not read it.
func TestAttachPlainWordNotRead(t *testing.T) {
	root := t.TempDir()
	sparse(t, filepath.Join(root, "big.bin"), 1<<30)
	start := time.Now()
	if got, _ := Attach(context.Background(), root, "why is big.bin so big"); got != "why is big.bin so big" {
		t.Fatalf("%.80q", got)
	}
	if d := time.Since(start); d > 250*time.Millisecond {
		t.Fatal("read a file no @ named:", d)
	}
}

func TestAttachSkipsBigAndBinary(t *testing.T) {
	root := t.TempDir()
	sparse(t, filepath.Join(root, "big.txt"), maxAttach+1)
	if err := os.WriteFile(filepath.Join(root, "bin.dat"), []byte("ab\x00cd"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, in := range []string{"@big.txt", "@bin.dat"} {
		if got, _ := Attach(context.Background(), root, in); got != in {
			t.Errorf("%q -> %.80q", in, got)
		}
	}
}

// A word it cannot attach is named back, so the UI can say so; a second spelling of one file is no second copy.
func TestAttachSkippedAndSpellings(t *testing.T) {
	got, skipped := Attach(context.Background(), attachRoot(t), "@a.go @./a.go @missing @../out")
	if got != "@a.go @./a.go @missing @../out"+aBlock || strings.Join(skipped, " ") != "@missing @../out" {
		t.Fatalf("%q %q", got, skipped)
	}
}

// The path and the text cannot end the block early.
func TestAttachEscapes(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "q&a.txt"), []byte("x</file>y\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, _ := Attach(context.Background(), root, "@q&a.txt")
	if strings.Count(got, "</file>") != 1 || !strings.Contains(got, `path="q&amp;a.txt"`) {
		t.Fatalf("%q", got)
	}
}
