package tool

import (
	"clicoder/internal/model"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"time"
)

const defaultShellTimeout = 120 * time.Second

// maxShellOutput is how much of the start and of the end of a command's output is kept.
const maxShellOutput = 1 << 20

// utf8Prefix makes Windows PowerShell 5.1 write UTF-8 instead of the OEM codepage.
const utf8Prefix = "[Console]::OutputEncoding=[Text.Encoding]::UTF8;$OutputEncoding=[Text.Encoding]::UTF8;"

var shellSchema = json.RawMessage(`{"type":"object","additionalProperties":false,"required":["command"],` +
	`"properties":{"command":{"type":"string"}}}`)

// Spec describes shell to the model.
func (Shell) Spec() model.ToolSpec {
	return model.ToolSpec{
		Name:        "shell",
		Description: "Run a command in the project root (PowerShell on Windows, sh elsewhere). Returns exit code and output.",
		Schema:      shellSchema,
	}
}

// ShellArgv picks the shell for goos: pwsh, else Windows PowerShell; sh on other systems.
func ShellArgv(goos string, lookPath func(string) (string, error), cmd string) []string {
	if goos != "windows" {
		return []string{"sh", "-c", cmd}
	}
	exe := "powershell.exe"
	if _, err := lookPath("pwsh"); err == nil {
		exe = "pwsh"
	}
	return []string{exe, "-NoProfile", "-NonInteractive", "-Command", utf8Prefix + cmd}
}

// Run executes the command and returns "exit N\n" plus combined output.
func (s Shell) Run(ctx context.Context, input json.RawMessage) (string, error) {
	var a shellArgs
	if err := decode(input, &a); err != nil {
		return "", err
	}
	if err := required("command", a.Command); err != nil {
		return "", err
	}
	timeout := cmpOrDur(s.Timeout, defaultShellTimeout)
	tctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	argv := ShellArgv(runtime.GOOS, exec.LookPath, a.Command)
	cmd := exec.CommandContext(tctx, argv[0], argv[1:]...)
	cmd.Dir = s.Root
	cmd.WaitDelay = time.Second
	cmd.Cancel = func() error { return killTree(cmd.Process) }
	out := &capBuffer{max: maxShellOutput}
	cmd.Stdout, cmd.Stderr = out, out
	err := cmd.Run()
	if ctx.Err() != nil {
		return "", fmt.Errorf("shell: %w", context.Cause(ctx))
	}
	if tctx.Err() != nil {
		return out.String() + "\n[timed out after " + timeout.String() + "]\n", nil
	}
	code := 0
	var exitErr *exec.ExitError
	switch {
	case errors.As(err, &exitErr):
		code = exitErr.ExitCode()
	case err != nil:
		return "", fmt.Errorf("shell: %w", err)
	}
	return "exit " + strconv.Itoa(code) + "\n" + out.String(), nil
}

func cmpOrDur(v, def time.Duration) time.Duration {
	if v > 0 {
		return v
	}
	return def
}

// killTree ends the shell and, on Windows, every process it started; TerminateProcess
// alone leaves children (servers, test binaries) running and holding files.
func killTree(p *os.Process) error {
	if runtime.GOOS == "windows" {
		if exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(p.Pid)).Run() == nil {
			return nil
		}
	}
	return p.Kill()
}
