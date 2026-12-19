package tool

import (
	"errors"
	"strings"
	"testing"
)

func TestGrepGlobPaths(t *testing.T) {
	root := t.TempDir()
	write(t, root, "src/a.go", "Hello\n")
	write(t, root, "src/deep/b.go", "Hello\n")
	write(t, root, "c.ts", "Hello\n")
	tests := []struct {
		glob string
		want []string
	}{
		{"*.go", []string{"src/a.go", "src/deep/b.go"}},
		{"**/*.go", []string{"src/a.go", "src/deep/b.go"}},
		{"src/*.go", []string{"src/a.go"}},
		{"src/**/*.go", []string{"src/a.go", "src/deep/b.go"}},
		{"*.ts", []string{"c.ts"}},
	}
	for _, tt := range tests {
		out, _ := run(t, Grep{Root: root}, `{"pattern":"Hello","glob":"`+tt.glob+`"}`)
		for _, w := range tt.want {
			if !strings.Contains(out, w+":1:") {
				t.Errorf("glob %q: missing %s in %q", tt.glob, w, out)
			}
		}
		if n := strings.Count(out, ":1:"); n != len(tt.want) {
			t.Errorf("glob %q: %d matches, want %d: %q", tt.glob, n, len(tt.want), out)
		}
	}
}

func TestGrepBadGlob(t *testing.T) {
	_, err := (Grep{Root: t.TempDir()}).Run(t.Context(), []byte(`{"pattern":"x","glob":"[a"}`))
	if !errors.Is(err, ErrBadInput) {
		t.Fatalf("err = %v, want ErrBadInput", err)
	}
}
