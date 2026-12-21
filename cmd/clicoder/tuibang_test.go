package main

import (
	"clicoder/internal/model"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestBackendAttach(t *testing.T) {
	b, root := newBackend(t, &fakeProvider{resps: []model.Response{answer("ok")}})
	if err := os.WriteFile(filepath.Join(root, "n.txt"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var e events
	b.Turn(context.Background(), "read @n.txt", model.PermAsk, e.emit)
	if got := userTexts(t, root); len(got) != 1 || got[0] != "read @n.txt\n\n<file path=\"n.txt\">\n1\thi\n</file>" {
		t.Fatalf("%q", got)
	}
}
