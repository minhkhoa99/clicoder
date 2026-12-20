package harness

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// A cloned repo must not pull files from outside it into the system prompt through links.
func TestProjectLayerRefusesLinks(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(filepath.Join(t.TempDir(), "x"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(secret, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(secret, "system.md"), []byte("SECRET KEY"), 0o644); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".clicoder"), 0o755); err != nil {
		t.Fatal(err)
	}
	link(t, filepath.Join(root, ".clicoder", "harness"), secret)
	h, err := Load("", root)
	if err == nil && strings.Contains(strings.Join(h.Static, "\n"), "SECRET KEY") {
		t.Fatal("file outside the project read through a link")
	}
	if err == nil || !strings.Contains(err.Error(), "link") {
		t.Fatalf("err = %v, want a link refusal", err)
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

func TestProjectSkillsLinkRefused(t *testing.T) {
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "a.md"), []byte("SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".clicoder", "harness"), 0o755); err != nil {
		t.Fatal(err)
	}
	link(t, filepath.Join(root, ".clicoder", "harness", "skills"), outside)
	if _, err := Load("", root); err == nil || !strings.Contains(err.Error(), "link") {
		t.Fatalf("err = %v, want a link refusal", err)
	}
}
