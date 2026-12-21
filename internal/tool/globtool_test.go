package tool

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGlobTool(t *testing.T) {
	root := t.TempDir()
	for _, f := range []string{"a.go", "sub/b.go", "sub/c.txt", ".git/x.go"} {
		p := filepath.Join(root, filepath.FromSlash(f))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, nil, 0o644)
	}
	g := Glob{Root: root}
	cases := map[string]string{"*.go": "a.go\nsub/b.go\n", "sub/*": "sub/b.go\nsub/c.txt\n", "*.rs": "no files match\n"}
	for pat, want := range cases {
		if out, err := runJSON(t, g, map[string]string{"pattern": pat}); err != nil || out != want {
			t.Errorf("%s: %q %v", pat, out, err)
		}
	}
	if out, _ := runJSON(t, g, map[string]string{"pattern": "*", "path": "sub"}); out != "sub/b.go\nsub/c.txt\n" {
		t.Errorf("path: %q", out)
	}
}
