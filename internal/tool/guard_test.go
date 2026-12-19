package tool

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// mklink /J needs no admin rights, so this runs on every Windows machine.
func TestResolveRejectsJunction(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("junctions are Windows-only")
	}
	root, outside := t.TempDir(), t.TempDir()
	write(t, outside, "secret.txt", "TOP SECRET\n")
	link := filepath.Join(root, "j")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, outside).CombinedOutput(); err != nil {
		t.Skipf("mklink: %v %s", err, out)
	}
	for _, p := range []string{"j/secret.txt", "j/new.txt", "j"} {
		if _, err := Resolve(root, p); !errors.Is(err, ErrOutsideRoot) {
			t.Errorf("Resolve(%q) err = %v, want ErrOutsideRoot", p, err)
		}
	}
}

func TestResolveRejectsDanglingSymlink(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	if err := os.Symlink(filepath.Join(outside, "new.txt"), filepath.Join(root, "l")); err != nil {
		t.Skipf("symlink: %v", err)
	}
	if _, err := Resolve(root, "l"); !errors.Is(err, ErrOutsideRoot) {
		t.Fatalf("err = %v, want ErrOutsideRoot", err)
	}
}
