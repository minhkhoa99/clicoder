package tool

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func runJSON(t *testing.T, tl interface {
	Run(context.Context, json.RawMessage) (string, error)
}, v any,
) (string, error) {
	t.Helper()
	b, _ := json.Marshal(v)
	return tl.Run(context.Background(), b)
}

func TestWriteCreatesAndOverwrites(t *testing.T) {
	root := t.TempDir()
	w := Write{Root: root}
	out, err := runJSON(t, w, map[string]string{"path": "a/b.txt", "content": "x\ny\n"})
	if err != nil || out != "wrote a/b.txt (2 lines)" {
		t.Fatal(out, err)
	}
	if _, err = runJSON(t, w, map[string]string{"path": "a/b.txt", "content": "z\n"}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "a", "b.txt")); string(b) != "z\n" {
		t.Fatalf("%q", b)
	}
	if _, err = runJSON(t, w, map[string]string{"path": ".git/config", "content": "x"}); !errors.Is(err, ErrProtected) {
		t.Fatal(err)
	}
	crlf := filepath.Join(root, "c.txt")
	_ = os.WriteFile(crlf, []byte("a\r\nb\r\n"), 0o644)
	if _, err = runJSON(t, w, map[string]string{"path": "c.txt", "content": "a\nc\n"}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(crlf); string(b) != "a\r\nc\r\n" {
		t.Fatalf("%q", b)
	}
	if _, err = runJSON(t, w, map[string]string{"path": "d.txt"}); !errors.Is(err, ErrBadInput) {
		t.Fatal("content is required:", err)
	}
}
