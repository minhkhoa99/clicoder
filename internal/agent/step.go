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
)

const maxParallelTools = 4

// readOnlyTools may run concurrently; any other tool in a batch makes it run in order,
// so two edits of one file, or a test run after an edit, never race.
var readOnlyTools = map[string]bool{"read": true, "grep": true}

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

// runOne applies the policy, runs one tool and returns its tool_result block.
func (a *Agent) runOne(ctx context.Context, call model.Block) model.Block {
	res := model.Block{Kind: model.BlockToolResult, ToolID: call.ToolID}
	fail := func(text string) model.Block { res.Text, res.IsError = text, true; return res }
	if ctx.Err() != nil {
		return fail("cancelled")
	}
	switch Decide(a.Cfg, call.ToolName, call.Input) {
	case DecideDeny:
		return fail("denied by policy")
	case DecideAsk:
		ok, err := a.ask(ctx, call)
		if err != nil || ctx.Err() != nil {
			return fail("cancelled")
		}
		if !ok {
			return fail("denied by user")
		}
	}
	tool := a.find(call.ToolName)
	if tool == nil {
		return fail("unknown tool " + call.ToolName)
	}
	a.Sink.OnTool(call.ToolName, call.Input)
	out, err := tool.Run(ctx, call.Input)
	switch {
	case ctx.Err() != nil:
		return fail("cancelled")
	case err != nil:
		return fail(err.Error())
	}
	res.Text, _ = budget.Truncate(out, budget.DefaultLimits)
	return res
}

// ask serializes prompts so parallel calls never interleave on the terminal.
func (a *Agent) ask(ctx context.Context, call model.Block) (bool, error) {
	a.askMu.Lock()
	defer a.askMu.Unlock()
	return a.Approver.Approve(ctx, call.ToolName, call.Input)
}

func (a *Agent) find(name string) Tool {
	for _, t := range a.Tools {
		if t.Spec().Name == name {
			return t
		}
	}
	return nil
}

// prefixMeta fingerprints the cached prefix (system + tools) of a request.
func prefixMeta(req model.Request) session.RequestMeta {
	tools, _ := json.Marshal(req.Tools)
	sys, _ := json.Marshal(req.System)
	return session.RequestMeta{PrefixHash: hash(append(sys, tools...)), ToolsHash: hash(tools)}
}

func hash(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}
