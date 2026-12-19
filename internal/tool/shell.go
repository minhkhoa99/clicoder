package tool

import (
	"bytes"
	"clicoder/internal/model"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strconv"
	"time"
)

const defaultShellTimeout = 120 * time.Second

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
	return []string{exe, "-NoProfile", "-NonInteractive", "-Command", cmd}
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
	ctx, cancel := context.WithTimeout(ctx, cmpOrDur(s.Timeout, defaultShellTimeout))
	defer cancel()
	argv := ShellArgv(runtime.GOOS, exec.LookPath, a.Command)
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = s.Root
	cmd.WaitDelay = time.Second
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	if ctx.Err() != nil {
		return "", fmt.Errorf("shell: %w", context.Cause(ctx))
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
