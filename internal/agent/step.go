package agent

import (
	"clicoder/internal/budget"
	"clicoder/internal/model"
	"clicoder/internal/session"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sync"
	"time"
)

const maxParallelTools = 4

// readOnlyTools may run concurrently; any other tool in a batch makes it run in order,
// so two edits of one file, or a test run after an edit, never race.
var readOnlyTools = map[string]bool{"read": true, "grep": true, "glob": true, "skill": true}

// runTools executes every tool_use in msg and logs all results as one message.
// It returns the number of calls and the context error if the turn was cancelled.
func (a *Agent) runTools(ctx context.Context, msg model.Message) (int, error) {
	var calls []model.Block
	parallel := true
	for _, b := range msg.Blocks {
		if b.Kind == model.BlockToolUse {
			calls = append(calls, b)
			parallel = parallel && readOnlyTools[b.ToolName]
		}
	}
	results := make([]model.Block, len(calls))
	if parallel {
		a.runParallel(ctx, calls, results)
	} else {
		for i, c := range calls {
			results[i] = a.runOne(ctx, c)
		}
	}
	err := a.record(session.KindToolResults, model.Message{Role: model.RoleUser, Blocks: results})
	if err != nil {
		return len(calls), err
	}
	return len(calls), ctx.Err()
}

// runParallel runs read-only calls, up to maxParallelTools at once.
func (a *Agent) runParallel(ctx context.Context, calls, results []model.Block) {
	sem := make(chan struct{}, maxParallelTools)
	var wg sync.WaitGroup
	for i, c := range calls {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[i] = a.runOne(ctx, c)
		}()
	}
	wg.Wait()
}

// runOne runs one tool call and shows it, with its result; also a refused call: the user sees what the
// model tried.
func (a *Agent) runOne(ctx context.Context, call model.Block) model.Block {
	a.Sink.OnTool(call.ToolID, call.ToolName, call.Input)
	res := a.runCall(ctx, call)
	a.Sink.OnToolEnd(call.ToolID, res.Text, res.IsError)
	return res
}

// runCall runs one tool call through hooks and policy and returns its tool_result block.
func (a *Agent) runCall(ctx context.Context, call model.Block) model.Block {
	res := model.Block{Kind: model.BlockToolResult, ToolID: call.ToolID}
	fail := func(text string) model.Block { res.Text, res.IsError = text, true; return res }
	call, refusal := a.admit(ctx, call)
	if refusal != "" {
		return fail(refusal)
	}
	tool := a.find(call.ToolName)
	if tool == nil {
		return fail("unknown tool " + call.ToolName)
	}
	if err := a.keepFile(call); err != nil {
		return fail("cannot keep the file for /undo: " + err.Error())
	}
	out, err := tool.Run(ctx, call.Input)
	if ctx.Err() != nil {
		return fail("cancelled")
	}
	if err != nil {
		out, res.IsError = err.Error(), true
	} else {
		a.noteTest(call, out)
	}
	out = a.postTool(ctx, call, out, res.IsError)
	res.Text, _ = budget.Truncate(out, budget.DefaultLimits)
	return res
}

// planRefusal is the tool result of an edit in plan mode.
const planRefusal = "Plan mode is read-only; ask the user to switch modes (shift+tab)"

// admit fires pre-tool, then applies the policy and asks the user, on the input as the
// hooks left it. Hooks can block a call but never approve one. A non-empty refusal is
// the error result to return instead of running.
func (a *Agent) admit(ctx context.Context, call model.Block) (model.Block, string) {
	if ctx.Err() != nil {
		return call, "cancelled"
	}
	in, reason, blocked := a.preTool(ctx, call)
	switch {
	case ctx.Err() != nil: // Ctrl+C while a hook ran: the hook's answer is moot
		return call, "cancelled"
	case blocked:
		return call, "blocked by hook: " + reason
	case in != nil:
		call.Input = in
	}
	switch Decide(a.Cfg, call.ToolName, call.Input) {
	case DecideDeny:
		return call, "denied by policy"
	case DecideReadOnly:
		return call, planRefusal
	case DecideAsk:
		ans, err := a.ask(ctx, call)
		switch {
		case err != nil || ctx.Err() != nil:
			return call, "cancelled"
		case !ans.Allow && ans.Reason != "":
			return call, "denied by user: " + ans.Reason
		case !ans.Allow:
			return call, "denied by user"
		}
	}
	return call, ""
}

func (a *Agent) find(name string) Tool { return findIn(a.Tools, name) }

// prefixMeta fingerprints the cached prefix (system + tools) of a request.
func prefixMeta(req model.Request, series int) session.RequestMeta {
	tools, _ := json.Marshal(req.Tools)
	sys, _ := json.Marshal(req.System)
	return session.RequestMeta{PrefixHash: hash(append(sys, tools...)), ToolsHash: hash(tools), Series: series}
}

func hash(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

// keepFile logs the file an edit or write is about to change, so /undo can put it back.
func (a *Agent) keepFile(call model.Block) error {
	if a.Snapshot == nil {
		return nil
	}
	fb, ok := a.Snapshot(call.ToolName, call.Input)
	if !ok {
		return nil
	}
	if err := a.Log.Append(session.Event{Kind: session.KindFileBefore, At: time.Now().UTC(), File: &fb}); err != nil {
		return err
	}
	return a.Log.Flush()
}
