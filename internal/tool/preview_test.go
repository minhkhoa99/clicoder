package tool

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestPreviewEdit(t *testing.T) {
	root := t.TempDir()
	_ = os.WriteFile(filepath.Join(root, "f.txt"), []byte("x\ny\n"), 0o644)
	in := func(v any) json.RawMessage { b, _ := json.Marshal(v); return b }
	p, before, after, ok := Preview(root, "edit", in(map[string]string{"path": "f.txt", "old": "y", "new": "z"}))
	if !ok || p != "f.txt" || before != "x\ny\n" || after != "x\nz\n" {
		t.Fatal(p, before, after, ok)
	}
	if _, _, _, ok = Preview(root, "edit", in(map[string]string{"path": "f.txt", "old": "q", "new": "z"})); ok {
		t.Fatal("old not found")
	}
	_, before, after, ok = Preview(root, "write", in(map[string]string{"path": "new.txt", "content": "c\n"}))
	if !ok || before != "" || after != "c\n" {
		t.Fatal(before, after, ok)
	}
	_, before, after, ok = Preview(root, "edit", in(map[string]string{"path": "n2.txt", "old": "", "new": "d\n"}))
	if !ok || before != "" || after != "d\n" {
		t.Fatal("create:", before, after, ok)
	}
	if _, _, _, ok = Preview(root, "read", in(map[string]string{"path": "f.txt"})); ok {
		t.Fatal("read has no preview")
	}
}
