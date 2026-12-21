package tool

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// Windows maps ".git." and the 8.3 name GIT~1 onto .git; both must stay protected.
func TestWriteGitAliases(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git", "hooks"), 0o755); err != nil {
		t.Fatal(err)
	}
	w := Write{Root: root}
	paths := []string{".git./hooks/pre-commit", ".git /hooks/x"}
	if runtime.GOOS == "windows" {
		if _, err := os.Stat(filepath.Join(root, "GIT~1")); err == nil {
			paths = append(paths, "GIT~1/hooks/post-checkout")
		} else {
			t.Log("no 8.3 names on this volume")
		}
	}
	for _, p := range paths {
		if _, err := runJSON(t, w, map[string]string{"path": p, "content": "x"}); !errors.Is(err, ErrProtected) {
			t.Errorf("%s: %v", p, err)
		}
	}
	if _, err := runJSON(t, w, map[string]string{"path": "git./x", "content": "x"}); err != nil {
		t.Fatal("a name that is not .git is fine:", err)
	}
}
