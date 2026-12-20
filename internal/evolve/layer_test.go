package evolve

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func layerDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), ".clicoder", "harness")
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func readLayer(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	if err != nil {
		return "<missing>"
	}
	return string(b)
}

func mustHash(t *testing.T, dir string) string {
	t.Helper()
	h, err := LayerHash(dir)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestLayerHashStable(t *testing.T) {
	dir := layerDir(t, map[string]string{"tools.md": "T", "skills/a.md": "A"})
	h := mustHash(t, dir)
	if len(h) != 12 || mustHash(t, dir) != h {
		t.Fatalf("hash %q", h)
	}
	for _, other := range []string{"history/x/tools.md", "sessions/s.jsonl", "notes.txt"} {
		p := filepath.Join(dir, filepath.FromSlash(other))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte("x"), 0o644)
	}
	if mustHash(t, dir) != h {
		t.Fatal("files outside the layer changed the hash")
	}
	_ = os.WriteFile(filepath.Join(dir, "skills", "a.md"), []byte("B"), 0o644)
	if mustHash(t, dir) == h {
		t.Fatal("a changed skill kept the hash")
	}
}

func TestApplyAndLesson(t *testing.T) {
	dir := layerDir(t, map[string]string{"lessons.md": "old lesson\n"})
	c := Candidate{File: "tools.md", Content: "T", Lesson: "use grep"}
	if err := Apply(dir, c); err != nil {
		t.Fatal(err)
	}
	if err := Apply(dir, c); err != nil {
		t.Fatal(err)
	}
	if readLayer(t, dir, "tools.md") != "T" || readLayer(t, dir, "lessons.md") != "old lesson\nuse grep\n" {
		t.Fatalf("tools %q lessons %q", readLayer(t, dir, "tools.md"), readLayer(t, dir, "lessons.md"))
	}
}

func TestAddLessonCap(t *testing.T) {
	var sb strings.Builder
	for i := range 60 {
		fmt.Fprintf(&sb, "lesson %d\n\n", i)
	}
	got := AddLesson(sb.String(), "  LESSON 5 ")
	if strings.Count(got, "\n") != 60 || strings.Contains(got, "LESSON 5") {
		t.Fatalf("duplicate kept or blank lines kept: %q", got)
	}
	got = AddLesson(sb.String(), "new")
	lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	if len(lines) != 60 || lines[0] != "lesson 1" || lines[59] != "new" {
		t.Fatalf("lines %d first %q last %q", len(lines), lines[0], lines[len(lines)-1])
	}
}

func TestRollbackExact(t *testing.T) {
	dir := layerDir(t, map[string]string{"tools.md": "T1", "lessons.md": "a\n"})
	a, err := Snapshot(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(dir, Candidate{File: "skills/new.md", Content: "N", Lesson: "b"}); err != nil {
		t.Fatal(err)
	}
	b, err := Snapshot(dir)
	if err != nil || b == a {
		t.Fatalf("second snapshot %q, err %v", b, err)
	}
	if err := Restore(dir, a); err != nil {
		t.Fatal(err)
	}
	if mustHash(t, dir) != a || readLayer(t, dir, "skills/new.md") != "<missing>" ||
		readLayer(t, dir, "lessons.md") != "a\n" {
		t.Fatalf("restored hash %s, files %q %q", mustHash(t, dir), readLayer(t, dir, "skills/new.md"),
			readLayer(t, dir, "lessons.md"))
	}
	for _, h := range []string{a, b} {
		if _, err := os.Stat(filepath.Join(dir, "history", h)); err != nil {
			t.Fatalf("snapshot %s gone: %v", h, err)
		}
	}
}

func TestRestoreUnknownHash(t *testing.T) {
	dir := layerDir(t, map[string]string{"tools.md": "T"})
	h := mustHash(t, dir)
	if err := Restore(dir, "abcdef123456"); !errors.Is(err, ErrNoSnapshot) {
		t.Fatalf("err = %v", err)
	}
	if err := Restore(dir, "../x"); !errors.Is(err, ErrNoSnapshot) {
		t.Fatalf("path hash: err = %v", err)
	}
	if mustHash(t, dir) != h {
		t.Fatal("layer changed")
	}
}

func TestCopyLayer(t *testing.T) {
	src := layerDir(t, map[string]string{"tools.md": "T", "skills/a.md": "A", "history/x/tools.md": "old"})
	dst := filepath.Join(t.TempDir(), "h")
	if err := CopyLayer(src, dst); err != nil {
		t.Fatal(err)
	}
	if readLayer(t, dst, "skills/a.md") != "A" || readLayer(t, dst, "history/x/tools.md") != "<missing>" {
		t.Fatal("copy wrong")
	}
	if err := CopyLayer(filepath.Join(t.TempDir(), "none"), dst); err != nil {
		t.Fatalf("missing source: %v", err)
	}
}

func TestLayerLinkRefused(t *testing.T) {
	outside := t.TempDir()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".clicoder"), 0o755); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, ".clicoder", "harness")
	link(t, dir, outside)
	if err := Apply(dir, Candidate{File: "tools.md", Content: "T", Reason: "r"}); !errors.Is(err, ErrLink) {
		t.Fatalf("err = %v", err)
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatalf("wrote outside: %v", entries)
	}
}

func link(t *testing.T, at, target string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", at, target).CombinedOutput(); err != nil {
			t.Skipf("mklink: %v %s", err, out)
		}
		return
	}
	if err := os.Symlink(target, at); err != nil {
		t.Skip(err)
	}
}
