package tool

import (
	"clicoder/internal/model"
	"context"
	"runtime"
	"strings"
	"testing"
	"time"
)

// pick returns the Windows (PowerShell) or POSIX form of a command.
func pick(win, posix string) string {
	if runtime.GOOS == "windows" {
		return win
	}
	return posix
}

func TestExecStdin(t *testing.T) {
	c := model.Command{Dir: t.TempDir(), Line: pick("$input | Write-Output", "cat"), Stdin: []byte("hello")}
	r, err := Exec(context.Background(), c)
	if err != nil || r.Code != 0 || !strings.Contains(r.Output, "hello") {
		t.Fatalf("got %+v, %v", r, err)
	}
}

func TestExecSplitStderr(t *testing.T) {
	line := pick("[Console]::Error.WriteLine('err'); Write-Output 'out'", "echo err >&2; echo out")
	r, err := Exec(context.Background(), model.Command{Dir: t.TempDir(), Line: line, SplitStderr: true})
	if err != nil || !strings.Contains(r.Output, "out") || strings.Contains(r.Output, "err") ||
		!strings.Contains(r.Stderr, "err") {
		t.Fatalf("got %+v, %v", r, err)
	}
}

func TestExecExitCode(t *testing.T) {
	r, err := Exec(context.Background(), model.Command{Dir: t.TempDir(), Line: "exit 3"})
	if err != nil || r.Code != 3 {
		t.Fatalf("got %+v, %v", r, err)
	}
}

func TestExecTimeout(t *testing.T) {
	start := time.Now()
	c := model.Command{Dir: t.TempDir(), Line: pick("Start-Sleep 5", "sleep 5"), Timeout: 200 * time.Millisecond}
	r, err := Exec(context.Background(), c)
	if err != nil || !r.TimedOut || time.Since(start) > 3*time.Second {
		t.Fatalf("got %+v, %v after %v", r, err, time.Since(start))
	}
}

// A native program's exit code must survive PowerShell, which reports only 0 or 1 by itself.
func TestExecNativeExitCode(t *testing.T) {
	line := pick(`cmd /c "exit 2"`, "sh -c 'exit 2'")
	r, err := Exec(context.Background(), model.Command{Dir: t.TempDir(), Line: line, SplitStderr: true})
	if err != nil || r.Code != 2 {
		t.Fatalf("got %+v, %v", r, err)
	}
	r, err = Exec(context.Background(), model.Command{Dir: t.TempDir(), Line: pick(`cmd /c "exit 0"`, "true")})
	if err != nil || r.Code != 0 {
		t.Fatalf("success: got %+v, %v", r, err)
	}
}
