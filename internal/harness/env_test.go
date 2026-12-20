package harness

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestEnv(t *testing.T) {
	now := time.Date(2026, 12, 20, 15, 4, 5, 0, time.UTC)
	tests := []struct {
		name, head, want string
	}{
		{"branch", "ref: refs/heads/feat/x\n", "git branch: feat/x\n"},
		{"detached", "0123456789abcdef\n", "git: detached 0123456\n"},
		{"no git", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			if tt.head != "" {
				writeHead(t, filepath.Join(root, ".git"), tt.head)
			}
			got := Env(root, now)
			prefix := "<env>\ndate: 2026-12-20\nos: " + runtime.GOOS + "\nroot: " + root + "\n"
			if got != prefix+tt.want+"</env>" {
				t.Fatalf("Env = %q", got)
			}
			if strings.Contains(got, "15:04") {
				t.Fatal("time of day leaked")
			}
		})
	}
}

func writeHead(t *testing.T, dir, head string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "HEAD"), []byte(head), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestEnvWorktree(t *testing.T) {
	root, gitdir := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".git"), []byte("gitdir: "+gitdir+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gitdir, "HEAD"), []byte("ref: refs/heads/wt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := Env(root, time.Now()); !strings.Contains(got, "git branch: wt\n") {
		t.Fatalf("Env = %q", got)
	}
}
