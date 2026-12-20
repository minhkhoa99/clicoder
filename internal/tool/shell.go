package tool

import (
	"clicoder/internal/model"
	"context"
	"encoding/json"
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

// exitSuffix makes PowerShell exit with a failed native program's own code: on its own,
// -Command reports only 0 or 1, so a hook's exit 2 (block) or a test's exit code would be lost.
const exitSuffix = "\nif (-not $?) { if ($LASTEXITCODE) { exit $LASTEXITCODE } else { exit 1 } }"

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
	return []string{exe, "-NoProfile", "-NonInteractive", "-Command", utf8Prefix + cmd + exitSuffix}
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
	r, err := Exec(ctx, model.Command{Dir: s.Root, Line: a.Command, Timeout: timeout})
	switch {
	case err != nil:
		return "", fmt.Errorf("shell: %w", err)
	case r.TimedOut:
		return r.Output + "\n[timed out after " + timeout.String() + "]\n", nil
	}
	return "exit " + strconv.Itoa(r.Code) + "\n" + r.Output, nil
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
