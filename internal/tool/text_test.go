package tool

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

func utf16LE(s string) []byte {
	out := []byte{0xFF, 0xFE}
	for _, u := range utf16.Encode([]rune(s)) {
		out = append(out, byte(u), byte(u>>8))
	}
	return out
}

// PowerShell 5.1 `>` writes UTF-16LE with a BOM.
func TestReadAndGrepUTF16(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "u.txt"), utf16LE("héllo\r\nworld\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, Read{Root: root}, `{"path":"u.txt"}`); err != nil || out != "1\théllo\n2\tworld\n" {
		t.Fatalf("read %q err %v", out, err)
	}
	if out, _ := run(t, Grep{Root: root}, `{"pattern":"wor"}`); out != "u.txt:2:world\n" {
		t.Fatalf("grep %q", out)
	}
}

func TestGrepClipsLongLine(t *testing.T) {
	root := t.TempDir()
	write(t, root, "min.js", strings.Repeat("a", 50000)+"NEEDLE"+strings.Repeat("b", 50000)+"\n")
	out, _ := run(t, Grep{Root: root}, `{"pattern":"NEEDLE"}`)
	if !strings.Contains(out, "NEEDLE") || len(out) > 400 {
		t.Fatalf("len %d: %.200q", len(out), out)
	}
}

func TestGrepPastHugeLine(t *testing.T) {
	root := t.TempDir()
	write(t, root, "big.txt", strings.Repeat("x", 17<<20)+"\nNEEDLE\n")
	if out, _ := run(t, Grep{Root: root}, `{"pattern":"NEEDLE"}`); out != "big.txt:2:NEEDLE\n" {
		t.Fatalf("grep %.200q", out)
	}
}

// The default read must fit the agent's 200-line output budget and say how to continue.
func TestReadDefaultFitsBudget(t *testing.T) {
	root := t.TempDir()
	write(t, root, "long.txt", strings.Repeat("line\n", 1000))
	out, _ := run(t, Read{Root: root}, `{"path":"long.txt"}`)
	if n := strings.Count(out, "\n"); n >= 200 || !strings.HasSuffix(out, "[more lines: use offset 181]\n") {
		t.Fatalf("%d lines, tail %q", n, out[max(0, len(out)-60):])
	}
}

func TestCapBufferKeepsHeadAndTail(t *testing.T) {
	b := &capBuffer{max: 1 << 20}
	_, _ = b.Write([]byte("START"))
	chunk := []byte(strings.Repeat("a", 64<<10))
	for range 80 {
		_, _ = b.Write(chunk)
	}
	_, _ = b.Write([]byte("END"))
	s := b.String()
	if len(s) > 2<<20+100 || !strings.HasPrefix(s, "START") || !strings.HasSuffix(s, "END") ||
		!strings.Contains(s, "bytes of output dropped") {
		t.Fatalf("len %d head %q tail %q", len(s), s[:10], s[len(s)-10:])
	}
}

// edit needs exact text, so read keeps ordinary long code lines whole.
func TestReadKeepsLongLines(t *testing.T) {
	root := t.TempDir()
	line := strings.Repeat("x", 1500)
	write(t, root, "a.go", line+"\n")
	if out, _ := run(t, Read{Root: root}, `{"path":"a.go"}`); out != "1\t"+line+"\n" {
		t.Fatalf("long line cut: len %d", len(out))
	}
}
