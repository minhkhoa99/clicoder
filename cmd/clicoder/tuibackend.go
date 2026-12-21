package main

import (
	"clicoder/internal/agent"
	"clicoder/internal/budget"
	"clicoder/internal/model"
	"clicoder/internal/tool"
	"clicoder/internal/tui"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

const closeWait = 5 * time.Second // on quit, how long the log waits for a turn that is still stopping

// Turn runs one turn in mode. The model learns of a switch into or out of plan mode from a line put
// before the text.
func (b *tuiBackend) Turn(
	ctx context.Context, text string, mode model.PermMode, emit func(tui.AgentEvent),
) tui.TurnEnd {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.emit = emit
	if err := b.open(ctx); err != nil {
		end := b.end(agent.TurnResult{}, err)
		end.Lost = true
		return end
	}
	b.a.Cfg.Mode = mode
	att, skipped := tool.Attach(ctx, b.cfg.Root, text)
	if len(skipped) > 0 {
		emit(tui.AgentEvent{Kind: tui.AgentWarn, Text: "not attached: " + strings.Join(skipped, " ")})
	}
	msg := agent.ModeNote(b.last, mode, b.turns == 0) + ranText(b.ran) + att
	res, err := b.a.Turn(ctx, msg)
	if res.Sent { // else the model never saw the note: send it again next turn
		b.sent = append(b.sent, sentTurn{text: text, mode: mode, ran: b.ran})
		b.last, b.turns, b.ran = mode, b.turns+1, nil
	}
	end := b.end(res, err)
	end.Lost = !res.Sent
	return end
}

// Compact summarizes the session now; before the first turn there is nothing to summarize.
func (b *tuiBackend) Compact(ctx context.Context, emit func(tui.AgentEvent)) tui.TurnEnd {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.emit = emit
	if b.a == nil {
		return tui.TurnEnd{Note: agent.ErrNothingToCompact.Error()}
	}
	res, err := b.a.Compact(ctx)
	end := b.end(res, err)
	switch {
	case errors.Is(err, agent.ErrNothingToCompact):
		end.Note, end.Err = agent.ErrNothingToCompact.Error(), false
	case err == nil && res.Warn == "":
		end.Note = "conversation compacted"
	}
	return end
}

// Reset ends the session: the next turn starts a new one. The UI calls it only between turns.
func (b *tuiBackend) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.endSession()
}

// endSession closes the session's log: the next turn opens a new one. The caller holds b.mu.
func (b *tuiBackend) endSession() {
	b.closeErr = errors.Join(b.closeErr, b.closeLog())
	b.a, b.turns, b.total, b.cost, b.ran, b.sent = nil, 0, model.Usage{}, 0, nil, nil
}

// close closes the session log on quit, waiting a little for a turn that is still stopping.
func (b *tuiBackend) close() error { return b.closeWithin(closeWait) }

// closeWithin closes the log, unless a turn still holds it after d: then it is the turn's to finish, and
// closing it now would race its last writes. Earlier close errors are reported once.
func (b *tuiBackend) closeWithin(d time.Duration) error {
	for end := time.Now().Add(d); !b.mu.TryLock(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			return errTurnRunning
		}
	}
	defer b.mu.Unlock()
	err := errors.Join(b.closeErr, b.closeLog())
	b.closeErr = nil
	return err
}

// closeLog closes the session log, if one is open.
func (b *tuiBackend) closeLog() error {
	if b.w == nil {
		return nil
	}
	err := b.w.Close()
	b.w = nil
	return err
}

// open builds the agent and its session on the first turn, and logs the code state it starts on.
func (b *tuiBackend) open(ctx context.Context) error {
	if b.a != nil {
		return nil
	}
	a, w, err := build(b.cfg, wiring{Out: b, Approver: b, Sink: b}, b.p)
	if err != nil {
		return err
	}
	b.a, b.w = a, w
	a.Cfg.Yes = false // in the UI, --yes only unlocks bypass mode; each turn's mode decides
	if !recordGit(ctx, b.cfg.Root, w, b) {
		return context.Canceled
	}
	return nil
}

// end adds the turn's usage to the session's totals and says how it ended.
func (b *tuiBackend) end(res agent.TurnResult, err error) tui.TurnEnd {
	note, bad := endNote(res, err)
	if res.Warn != "" {
		note = strings.TrimSpace(note + "\nwarning: " + res.Warn)
	}
	b.total = budget.Add(budget.Add(b.total, res.Usage), res.SubUsage)
	if b.a != nil {
		b.cost += budget.Cost(res.Usage, budget.Prices[b.a.Cfg.Model]) + res.SubCost
	}
	return tui.TurnEnd{Status: b.status(), Note: note, Err: bad}
}

// status is the session's totals for the status line.
func (b *tuiBackend) status() tui.Status {
	t := b.total
	st := tui.Status{Tokens: t.Input + t.CacheRead + t.CacheWrite + t.Output, Cost: b.cost, Cache: budget.CacheRatio(t)}
	if b.a != nil {
		_, st.HasCost = budget.Prices[b.a.Cfg.Model]
		if b.a.Cfg.Window > 0 {
			st.Ctx = float64(b.a.Used) / float64(b.a.Cfg.Window)
		}
	}
	return st
}

// Approve asks the user through the UI; a stopped turn is a no.
func (b *tuiBackend) Approve(ctx context.Context, name string, input json.RawMessage) (model.Approval, error) {
	reply := make(chan model.Approval, 1) // buffered: the UI answers without waiting for this turn
	ev := tui.AgentEvent{Kind: tui.AgentAsk, Tool: name, Input: input, Reply: reply}
	parts := strings.Split(name, " › ") // the input is final here: pre-tool hooks have run
	_, ev.Before, ev.After, ev.Preview = tool.Preview(b.cfg.Root, parts[len(parts)-1], input)
	if name == "shell" {
		var in struct{ Command string }
		_ = json.Unmarshal(input, &in) // bad input: no pattern, so no "always"
		ev.Pattern = agent.ShellPattern(in.Command)
	}
	b.emit(ev)
	select {
	case ans := <-reply:
		return ans, nil
	case <-ctx.Done():
		return model.Approval{}, nil
	}
}

// OnText streams the answer to the UI.
func (b *tuiBackend) OnText(text string) { b.emit(tui.AgentEvent{Kind: tui.AgentText, Text: text}) }

// OnTool shows a tool call in the UI, with what an edit or write would change.
func (b *tuiBackend) OnTool(id, name string, input json.RawMessage) {
	parts := strings.Split(name, " › ") // a subagent's call: "task › edit"
	_, before, after, ok := tool.Preview(b.cfg.Root, parts[len(parts)-1], input)
	b.emit(tui.AgentEvent{
		Kind: tui.AgentTool, ID: id, Tool: name, Input: input, Before: before, After: after, Preview: ok,
	})
}

// OnToolEnd marks the call done in the UI, with its result.
func (b *tuiBackend) OnToolEnd(id, out string, isErr bool) {
	b.emit(tui.AgentEvent{Kind: tui.AgentToolEnd, ID: id, Text: out, Err: isErr})
}

// Write shows each line of warnings and notes as a UI notice.
func (b *tuiBackend) Write(p []byte) (int, error) {
	for _, l := range strings.Split(string(p), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			b.emit(tui.AgentEvent{Kind: tui.AgentWarn, Text: l})
		}
	}
	return len(p), nil
}
