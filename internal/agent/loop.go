package agent

import (
	"clicoder/internal/budget"
	"clicoder/internal/model"
	"clicoder/internal/session"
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
	user := model.Message{Role: model.RoleUser, Blocks: []model.Block{{Kind: model.BlockText, Text: text}}}
	var res TurnResult
	if err := a.record(session.KindUser, user); err != nil {
		return res, err
	}
	for res.Steps < cmpOr(a.Cfg.MaxSteps, defaultMaxSteps) {
		res.Steps++
		resp, err := a.step(ctx)
		if err != nil {
			return res, a.endTurn(&res, err)
		}
		res.Usage, res.Stop = budget.Add(res.Usage, resp.Usage), resp.Stop
		if resp.Stop != model.StopToolUse {
			res.Text = finalText(resp)
			return res, a.endTurn(&res, a.answerUnrun(resp))
		}
		n, err := a.runTools(ctx, resp.Message)
		res.Tools += n
		if err != nil {
			return res, a.endTurn(&res, err)
		}
	}
	return res, a.endTurn(&res, ErrMaxSteps)
}

// step makes one model call and logs the assistant message.
func (a *Agent) step(ctx context.Context) (model.Response, error) {
	req := a.request()
	meta := prefixMeta(req)
	if err := a.Log.Append(session.Event{Kind: session.KindRequestMeta, At: time.Now().UTC(), Meta: &meta}); err != nil {
		return model.Response{}, err
	}
	resp, err := a.Provider.Stream(ctx, req, a.Sink.OnText)
	if err != nil {
		return resp, err
	}
	ev := session.Event{Kind: session.KindAssistant, At: time.Now().UTC(), Usage: &resp.Usage, Stop: resp.Stop}
	if !kept(resp) {
		// An empty assistant turn is rejected by the API, and refused output must be dropped.
		ev.Kind, ev.Msg = session.KindDiscarded, &resp.Message
		return resp, errors.Join(a.Log.Append(ev), a.Log.Flush())
	}
	return resp, a.appendMsg(ev, resp.Message)
}

func (a *Agent) request() model.Request {
	specs := make([]model.ToolSpec, 0, len(a.Tools))
	for _, t := range a.Tools {
		specs = append(specs, t.Spec())
	}
	return model.Request{
		Model: a.Cfg.Model, Effort: a.Cfg.Effort, MaxTokens: maxTokens,
		System: a.Harness.Sections, StaticCount: len(a.Harness.Sections),
		Tools: specs, Messages: a.History,
	}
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

func (a *Agent) endTurn(res *TurnResult, cause error) error {
	status := "done"
	switch {
	case errors.Is(cause, context.Canceled):
		status = "cancelled"
	case cause != nil:
		status = "error: " + cause.Error()
	}
	if err := a.closeReply(noReplyReason(*res, cause)); err != nil {
		cause = errors.Join(cause, err)
	}
	turn := session.TurnEnd{Status: status, Usage: res.Usage, Steps: res.Steps}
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
