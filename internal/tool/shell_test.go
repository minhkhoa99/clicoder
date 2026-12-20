package tool

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestShellArgv(t *testing.T) {
	found := func(string) (string, error) { return "/x/pwsh", nil }
	missing := func(string) (string, error) { return "", exec.ErrNotFound }
	ps := utf8Prefix + "ls" + exitSuffix
	tests := []struct {
		goos string
		look func(string) (string, error)
		want []string
	}{
		{"windows", found, []string{"pwsh", "-NoProfile", "-NonInteractive", "-Command", ps}},
		{"windows", missing, []string{"powershell.exe", "-NoProfile", "-NonInteractive", "-Command", ps}},
		{"linux", missing, []string{"sh", "-c", "ls"}},
	}
	for _, tt := range tests {
		if got := ShellArgv(tt.goos, tt.look, "ls"); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.goos, got, tt.want)
		}
	}
}

func TestShellRunsInRoot(t *testing.T) {
	root := t.TempDir()
	write(t, root, "marker.txt", "x")
	cmd := "ls"
	if runtime.GOOS == "windows" {
		cmd = "Get-ChildItem -Name"
	}
	got, err := run(t, Shell{Root: root}, `{"command":"`+cmd+`"}`)
	if err != nil || !strings.HasPrefix(got, "exit 0\n") || !strings.Contains(got, "marker.txt") {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestShellNonZeroExit(t *testing.T) {
	got, err := run(t, Shell{Root: t.TempDir()}, `{"command":"exit 3"}`)
	if err != nil || !strings.HasPrefix(got, "exit 3\n") {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestShellCancel(t *testing.T) {
	cmd := "sleep 30"
	if runtime.GOOS == "windows" {
		cmd = "Start-Sleep -Seconds 30"
	}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	start := time.Now()
	_, err := Shell{Root: t.TempDir()}.Run(ctx, json.RawMessage(`{"command":"`+cmd+`"}`))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("took %v after cancel", d)
	}
}

func TestShellSpec(t *testing.T) {
	s := NewSet(t.TempDir()).Shell.Spec()
	if s.Name != "shell" || len(strings.Fields(s.Description)) > 25 {
		t.Fatalf("spec %+v", s)
	}
}

func TestShellUTF8OnWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("PowerShell codepage issue is Windows-only")
	}
	out, _ := run(t, Shell{Root: t.TempDir()}, `{"command":"Write-Output 'Tiếng Việt ✓'"}`)
	if !strings.Contains(out, "Tiếng Việt ✓") {
		t.Fatalf("output %q", out)
	}
}

// Cancelling must kill the whole process tree, not only the shell.
func TestShellCancelKillsChildren(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("process-tree kill test is Windows-only")
	}
	root := t.TempDir()
	cmd := `powershell -NoProfile -Command "Start-Sleep -Seconds 3; Set-Content -Path marker.txt -Value x"`
	ctx, cancel := context.WithTimeout(t.Context(), 1500*time.Millisecond)
	defer cancel()
	in, _ := json.Marshal(map[string]string{"command": cmd})
	if _, err := (Shell{Root: root}).Run(ctx, in); err == nil {
		t.Fatal("want cancel error")
	}
	time.Sleep(3 * time.Second)
	if _, err := os.Stat(filepath.Join(root, "marker.txt")); err == nil {
		t.Fatal("child process survived cancel and wrote marker.txt")
	}
}

func TestShellTimeoutKeepsOutput(t *testing.T) {
	cmd := `{"command":"echo early; sleep 10"}`
	if runtime.GOOS == "windows" {
		cmd = `{"command":"Write-Output early; Start-Sleep -Seconds 10"}`
	}
	out, err := run(t, Shell{Root: t.TempDir(), Timeout: 2 * time.Second}, cmd)
	if err != nil || !strings.Contains(out, "early") || !strings.Contains(out, "[timed out after 2s]") {
		t.Fatalf("out=%q err=%v", out, err)
	}
}
