package agent

import (
	"clicoder/internal/budget"
	"clicoder/internal/hook"
	"clicoder/internal/model"
	"clicoder/internal/session"
	"cmp"
	"context"
	"errors"
	"strings"
	"time"
)

const (
	defaultMaxSteps = 50
	maxTokens       = 64000
)

// Turn sends one user message and loops model -> tools until the model stops.
// Every model-visible message is logged before it is used.
func (a *Agent) Turn(ctx context.Context, text string) (TurnResult, error) {
	var res TurnResult
	a.spent, a.lastTest, a.endFired, a.subCost = 0, model.TestNone, false, 0
	a.turnOut, a.subWarn, a.subUsage = 0, "", model.Usage{}
	nudges := 0
	if err := a.maybeCompact(ctx, &res); err != nil {
		return res, a.endTurn(ctx, &res, err)
	}
	if err := a.record(session.KindUser, userText(text)); err != nil {
		return res, err
	}
	res.Sent = true
	if err := a.sendEnv(); err != nil {
		return res, err
	}
	for res.Steps < cmpOr(a.Cfg.MaxSteps, defaultMaxSteps) {
		done, err := a.iterate(ctx, &res, &nudges)
		if done {
			return res, a.endTurn(ctx, &res, err)
		}
	}
	return res, a.endTurn(ctx, &res, ErrMaxSteps)
}

// iterate runs one step: pre-step, the model call, then its tools or the turn's end.
// done means the turn is over, with err as its cause (nil for a normal end).
func (a *Agent) iterate(ctx context.Context, res *TurnResult, nudges *int) (bool, error) {
	res.Steps++
	p := a.payload(hook.PreStep)
	p.Step = res.Steps
	if err := a.gate(ctx, p, hook.PreStep); err != nil {
		return true, err
	}
	resp, err := a.step(ctx, res)
	if err != nil {
		return true, err
	}
	res.Usage, res.Stop = budget.Add(res.Usage, resp.Usage), resp.Stop
	a.turnOut = res.Usage.Output
	if resp.Stop != model.StopToolUse {
		res.Text = finalText(resp)
		again, err := a.sendBack(ctx, res, resp, nudges)
		if again && err == nil {
			return false, nil
		}
		return true, errors.Join(err, a.answerUnrun(resp))
	}
	n, err := a.runTools(ctx, resp.Message)
	res.Tools += n
	if err == nil {
		// A long turn can fill the window between steps; every tool_use is answered here.
		err = a.maybeCompact(ctx, res)
	}
	return err != nil, err
}

// step makes one model call and logs the assistant message.
func (a *Agent) step(ctx context.Context, res *TurnResult) (model.Response, error) {
	req := a.request()
	meta := prefixMeta(req, a.Series)
	p := a.payload(hook.PreRequest)
	p.Step, p.Model, p.Messages, p.PrefixHash = res.Steps, req.Model, len(req.Messages), meta.PrefixHash
	if err := a.gate(ctx, p, hook.PreRequest); err != nil {
		return model.Response{}, err
	}
	if a.lastPrefix != "" && meta.PrefixHash != a.lastPrefix {
		res.Warn = "cache prefix changed"
	}
	a.lastPrefix = meta.PrefixHash
	if err := a.Log.Append(session.Event{Kind: session.KindRequestMeta, At: time.Now().UTC(), Meta: &meta}); err != nil {
		return model.Response{}, err
	}
	resp, err := a.Provider.Stream(ctx, req, a.Sink.OnText)
	if err != nil {
		return resp, err
	}
	a.Used = resp.Usage.Input + resp.Usage.CacheRead + resp.Usage.CacheWrite
	ev := session.Event{Kind: session.KindAssistant, At: time.Now().UTC(), Usage: &resp.Usage, Stop: resp.Stop}
	if !kept(resp) {
		// An empty assistant turn is rejected by the API, and refused output must be dropped.
		ev.Kind, ev.Msg = session.KindDiscarded, &resp.Message
		return resp, errors.Join(a.Log.Append(ev), a.Log.Flush())
	}
	return resp, a.appendMsg(ev, resp.Message)
}

// request builds the next call from the pinned prefix and the append-only history.
func (a *Agent) request() model.Request {
	return model.Request{
		Model: a.Cfg.Model, Effort: a.Cfg.Effort, MaxTokens: maxTokens,
		System: a.Prefix.System, StaticCount: a.Prefix.StaticCount, Tools: a.Prefix.Tools,
		Messages: a.History, TaskBudget: a.Cfg.TaskBudget, TaskRemaining: a.taskRemaining(),
	}
}

// taskRemaining is the budget left after a compaction in this turn, so the fresh
// conversation does not get the whole budget again; 0 sends none.
func (a *Agent) taskRemaining() int {
	if a.Cfg.TaskBudget <= 0 || a.spent <= 0 {
		return 0
	}
	return max(a.Cfg.TaskBudget-a.spent, 1)
}

// sendEnv logs the env block as a system message when it changed since the last one.
func (a *Agent) sendEnv() error {
	if a.Env == nil {
		return nil
	}
	e := a.Env()
	if e == "" || e == lastSystem(a.History) {
		return nil
	}
	return a.record(session.KindSystem, model.Message{
		Role: model.RoleSystem, Blocks: []model.Block{{Kind: model.BlockText, Text: e}},
	})
}

func lastSystem(h []model.Message) string {
	for i := len(h) - 1; i >= 0; i-- {
		if h[i].Role == model.RoleSystem {
			return textOf(h[i])
		}
	}
	return ""
}

func (a *Agent) record(kind session.EventKind, m model.Message) error {
	return a.appendMsg(session.Event{Kind: kind, At: time.Now().UTC()}, m)
}

// appendMsg logs m, then appends it to History, so History never holds unlogged messages.
func (a *Agent) appendMsg(ev session.Event, m model.Message) error {
	ev.Msg = &m
	if err := a.Log.Append(ev); err != nil {
		return err
	}
	a.History = append(a.History, m)
	return a.Log.Flush()
}

func (a *Agent) endTurn(ctx context.Context, res *TurnResult, cause error) error {
	status := turnStatus(*res, cause)
	res.Test, res.SubCost, res.SubUsage = a.lastTest, a.subCost, a.subUsage
	res.Warn = cmp.Or(res.Warn, a.subWarn)
	if !a.endFired {
		a.turnEnd(context.WithoutCancel(ctx), res, status) // only reports: a block is ignored here
	}
	if err := a.closeReply(noReplyReason(*res, cause)); err != nil {
		cause = errors.Join(cause, err)
	}
	turn := session.TurnEnd{Status: status, Usage: res.Usage, Steps: res.Steps, Test: res.Test}
	if res.SubUsage != (model.Usage{}) {
		turn.Sub = &res.SubUsage
	}
	if err := a.Log.Append(session.Event{Kind: session.KindTurnEnd, At: time.Now().UTC(), Turn: &turn}); err != nil {
		return errors.Join(cause, err)
	}
	return errors.Join(cause, a.Log.Flush())
}

func finalText(resp model.Response) string {
	switch resp.Stop {
	case model.StopRefusal:
		return "refused: " + resp.RefusalCategory
	case model.StopMaxTokens:
		return textOf(resp.Message) + "\n[stopped: max_tokens]"
	}
	return textOf(resp.Message)
}

func textOf(m model.Message) string {
	var b strings.Builder
	for _, bl := range m.Blocks {
		if bl.Kind == model.BlockText {
			b.WriteString(bl.Text)
		}
	}
	return b.String()
}

func cmpOr(v, def int) int {
	if v > 0 {
		return v
	}
	return def
}

// sendBack fires turn-end after a finished reply. A block, at most maxTurnEndBlocks times a
// turn, logs the hook's reason as a user message and reports that the turn goes on.
// A discarded reply ends the turn: the history may end in the env system message, which
// a user message must not follow. A subagent is never sent back: its parent decides.
func (a *Agent) sendBack(ctx context.Context, res *TurnResult, resp model.Response, nudges *int) (bool, error) {
	if resp.Stop != model.StopEndTurn || !kept(resp) || a.ParentID != "" || *nudges >= maxTurnEndBlocks {
		return false, nil
	}
	r := a.turnEnd(ctx, res, "done")
	if !r.Block {
		return false, nil
	}
	*nudges++
	a.endFired = false
	return true, a.record(session.KindUser, userText("[turn-end hook] "+r.Reason))
}
