package tool

import (
	"bytes"
	"clicoder/internal/model"
	"context"
	"errors"
	"os/exec"
	"runtime"
	"time"
)

// Exec runs one command line through the platform shell in c.Dir, killing the whole
// process tree on timeout or cancel. Cancel returns the context's cause; a timeout
// returns TimedOut with the output so far. Timeout 0 means none.
func Exec(ctx context.Context, c model.Command) (model.CommandResult, error) {
	tctx, cancel := ctx, context.CancelFunc(func() {})
	if c.Timeout > 0 {
		tctx, cancel = context.WithTimeout(ctx, c.Timeout)
	}
	defer cancel()
	argv := ShellArgv(runtime.GOOS, exec.LookPath, c.Line)
	cmd := exec.CommandContext(tctx, argv[0], argv[1:]...)
	cmd.Dir = c.Dir
	cmd.WaitDelay = time.Second
	cmd.Cancel = func() error { return killTree(cmd.Process) }
	if c.Stdin != nil {
		cmd.Stdin = bytes.NewReader(c.Stdin)
	}
	out, errOut := &capBuffer{max: maxShellOutput}, &capBuffer{max: maxShellOutput}
	cmd.Stdout, cmd.Stderr = out, out
	if c.SplitStderr {
		cmd.Stderr = errOut
	}
	err := cmd.Run()
	if ctx.Err() != nil {
		return model.CommandResult{}, context.Cause(ctx)
	}
	res := model.CommandResult{Output: out.String(), Stderr: errOut.String(), TimedOut: tctx.Err() != nil}
	var exitErr *exec.ExitError
	switch {
	case res.TimedOut:
		return res, nil
	case errors.As(err, &exitErr):
		res.Code = exitErr.ExitCode()
	case err != nil:
		return model.CommandResult{}, err
	}
	return res, nil
}
