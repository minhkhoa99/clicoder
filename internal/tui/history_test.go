package tui

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func countLines(t *testing.T, p string) int {
	t.Helper()
	b, err := os.ReadFile(p)
	must(t, err)
	return bytes.Count(b, []byte("\n"))
}

func TestHistoryFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "h", "history.jsonl")
	if h, err := loadHistory(p, "/a"); err != nil || h != nil {
		t.Fatal(h, err)
	}
	for _, s := range []string{"1", "2"} {
		must(t, appendHistory(p, "/a", s))
	}
	must(t, appendHistory(p, "/b", "other"))
	if h, _ := loadHistory(p, "/a"); !slices.Equal(h, []string{"1", "2"}) {
		t.Fatal(h)
	}
}

func TestHistoryTrim(t *testing.T) {
	p := filepath.Join(t.TempDir(), "history.jsonl")
	for i := range 2001 {
		must(t, appendHistory(p, "/a", strconv.Itoa(i)))
	}
	h, _ := loadHistory(p, "/a")
	if len(h) != 500 || h[499] != "2000" {
		t.Fatal(len(h), h[len(h)-1])
	}
	if n := countLines(t, p); n != 1000 {
		t.Fatal("file not rewritten to last 1000:", n)
	}
}

func TestHistorySkipsBadLines(t *testing.T) {
	p := filepath.Join(t.TempDir(), "history.jsonl")
	must(t, os.WriteFile(p, []byte("not json\n{\"cwd\":\"/a\",\"text\":\"ok\"}\n"), 0o600))
	if h, err := loadHistory(p, "/a"); err != nil || !slices.Equal(h, []string{"ok"}) {
		t.Fatal(h, err)
	}
}

func TestHistorySkipsHugeEntries(t *testing.T) {
	p := filepath.Join(t.TempDir(), "h.jsonl")
	must(t, appendHistory(p, "/p", strings.Repeat("x", histEntryMax+1)))
	must(t, appendHistory(p, "/p", "small"))
	if h, _ := loadHistory(p, "/p"); !slices.Equal(h, []string{"small"}) {
		t.Fatal(len(h))
	}
}

func TestRewriteHistorySkipsWhenFileGrew(t *testing.T) {
	p := filepath.Join(t.TempDir(), "h.jsonl")
	must(t, os.WriteFile(p, []byte("a\nb\n"), 0o600))
	must(t, rewriteHistory(p, []string{"b"}, 2))
	if b, _ := os.ReadFile(p); string(b) != "a\nb\n" {
		t.Fatalf("trimmed a file another instance wrote to: %q", b)
	}
	must(t, rewriteHistory(p, []string{"b"}, 4))
	if b, _ := os.ReadFile(p); string(b) != "b\n" {
		t.Fatalf("%q", b)
	}
	if m, _ := filepath.Glob(p + "*.tmp"); len(m) != 0 {
		t.Fatal("temp left", m)
	}
}

func TestHistoryCwdCaseOnWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows paths only")
	}
	p := filepath.Join(t.TempDir(), "h.jsonl")
	must(t, appendHistory(p, `D:\Proj`, "x"))
	if h, _ := loadHistory(p, `d:\proj`); len(h) != 1 {
		t.Fatal(h)
	}
}
