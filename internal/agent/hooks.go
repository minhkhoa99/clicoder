package agent

import (
	"clicoder/internal/hook"
	"clicoder/internal/model"
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// minTaskBudget is the API's minimum task_budget total.
const minTaskBudget = 20000

// maxTurnEndBlocks caps how often a turn-end hook can send the model back to work.
const maxTurnEndBlocks = 3

// payload holds the fields every event carries.
func (a *Agent) payload(n hook.Name) hook.Payload {
	return hook.Payload{Event: n.Event(), Session: a.SessionID, Parent: a.ParentID, Cwd: a.Cwd}
}

// gate fires a pre-step or pre-request event; a block becomes ErrBlocked.
func (a *Agent) gate(ctx context.Context, p hook.Payload, n hook.Name) error {
	if r := a.Hooks.Fire(ctx, n, p); r.Block {
		return fmt.Errorf("%w: %s", ErrBlocked, r.Reason)
	}
	return nil
}

// preTool fires pre-tool; it returns a replaced input (or nil) and whether a hook blocked.
func (a *Agent) preTool(ctx context.Context, call model.Block) (json.RawMessage, string, bool) {
	p := a.payload(hook.PreTool)
	p.Tool, p.Input = call.ToolName, call.Input
	r := a.Hooks.Fire(ctx, hook.PreTool, p)
	return r.Input, r.Reason, r.Block
}

// postTool fires post-tool; a block's reason is appended to the output the model sees.
func (a *Agent) postTool(ctx context.Context, call model.Block, out string, isErr bool) string {
	p := a.payload(hook.PostTool)
	p.Tool, p.Input, p.Output, p.IsError = call.ToolName, call.Input, &out, &isErr
	if r := a.Hooks.Fire(ctx, hook.PostTool, p); r.Block {
		return out + "\n[hook] " + r.Reason
	}
	return out
}

// turnEnd fires turn-end once per ending, with the turn's totals.
func (a *Agent) turnEnd(ctx context.Context, res *TurnResult, status string) hook.Result {
	a.endFired = true
	p := a.payload(hook.TurnEnd)
	u := res.Usage
	p.Status, p.Steps, p.Test, p.Usage = status, res.Steps, testName(a.lastTest), &u
	return a.Hooks.Fire(ctx, hook.TurnEnd, p)
}

// noteTest records the outcome of a shell command that matches a test pattern.
func (a *Agent) noteTest(call model.Block, out string) {
	if call.ToolName != "shell" || len(a.Cfg.Test) == 0 {
		return
	}
	var in shellArgs
	// A piped or chained command's exit code is its last part's, not the test's.
	if json.Unmarshal(call.Input, &in) != nil || len(segments(in.Command)) != 1 || !matchAny(a.Cfg.Test, in.Command) {
		return
	}
	line, _, _ := strings.Cut(out, "\n")
	code, err := strconv.Atoi(strings.TrimPrefix(line, "exit "))
	switch {
	case err != nil:
		a.lastTest = model.TestFail // timed out or killed before an exit code
	case code == 0:
		a.lastTest = model.TestPass
	default:
		a.lastTest = model.TestFail
	}
}

func testName(s model.TestStatus) string {
	switch s {
	case model.TestPass:
		return "pass"
	case model.TestFail:
		return "fail"
	}
	return ""
}
