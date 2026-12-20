package agent

import (
	"clicoder/internal/budget"
	"clicoder/internal/model"
	"clicoder/internal/session"
	"context"
	"errors"
	"slices"
	"time"
)

const (
	compactPrompt = "Summarize this conversation so work can continue in a fresh one: the goal, decisions made, " +
		"files changed, current state and next steps. Reply with the summary only; do not call tools."
	summaryLead = "Summary of the earlier conversation:\n"
)

// maybeCompact starts a fresh conversation from a summary when the last request passed 70%
// of the context window. The old history stays in the log, unedited. A failed summary only
// warns: the turn goes on with the full history. Only cancellation and log errors stop it.
func (a *Agent) maybeCompact(ctx context.Context, res *TurnResult) error {
	if a.Cfg.Window <= 0 || len(a.History) == 0 || !budget.ShouldCompact(a.Used, a.Cfg.Window) {
		return nil
	}
	a.series++
	req := a.request()
	req.Messages = append(slices.Clone(a.History), userText(compactPrompt))
	meta := prefixMeta(req, a.series)
	a.lastPrefix = meta.PrefixHash
	if err := a.Log.Append(session.Event{Kind: session.KindRequestMeta, At: time.Now().UTC(), Meta: &meta}); err != nil {
		return err
	}
	resp, err := a.Provider.Stream(ctx, req, func(string) {})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		res.Warn = "compaction failed: " + err.Error()
		return nil
	}
	res.Usage = budget.Add(res.Usage, resp.Usage)
	summary := textOf(resp.Message)
	if resp.Stop != model.StopEndTurn || summary == "" || hasToolUse(resp.Message) {
		res.Warn = "compaction failed: no summary (" + resp.Stop.String() + ")"
		ev := session.Event{Kind: session.KindDiscarded, At: time.Now().UTC(), Usage: &resp.Usage, Msg: &resp.Message}
		return errors.Join(a.Log.Append(ev), a.Log.Flush())
	}
	return a.startFresh(summary, resp.Usage)
}

// startFresh logs the compaction and replaces History with the summary message.
func (a *Agent) startFresh(summary string, u model.Usage) error {
	msg := userText(summaryLead + summary)
	ev := session.Event{
		Kind: session.KindCompaction, At: time.Now().UTC(), Msg: &msg,
		Compact: &session.Compaction{Prompt: compactPrompt, Usage: u},
	}
	if err := errors.Join(a.Log.Append(ev), a.Log.Flush()); err != nil {
		return err
	}
	a.History, a.Used = []model.Message{msg}, 0
	return nil
}

func userText(s string) model.Message {
	return model.Message{Role: model.RoleUser, Blocks: []model.Block{{Kind: model.BlockText, Text: s}}}
}

// hasToolUse reports a reply that wanted to keep working instead of summarizing.
func hasToolUse(m model.Message) bool {
	for _, b := range m.Blocks {
		if b.Kind == model.BlockToolUse {
			return true
		}
	}
	return false
}
