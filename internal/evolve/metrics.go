package evolve

import (
	"clicoder/internal/budget"
	"clicoder/internal/model"
	"clicoder/internal/session"
	"strings"
)

const (
	maxErrors   = 10
	maxErrorLen = 300
	nudgePrefix = "[turn-end hook]"
)

// Collect computes a session's metrics from its log. Pure.
func Collect(id string, evs []session.Event) Metrics {
	m := Metrics{ID: id}
	names := map[string]string{} // tool_use id -> tool name
	for _, e := range evs {
		switch {
		case e.Kind == session.KindUser && e.Msg != nil && !strings.HasPrefix(text(*e.Msg), nudgePrefix):
			m.Turns++
		case e.Kind == session.KindAssistant && e.Msg != nil:
			for _, b := range e.Msg.Blocks {
				names[b.ToolID] = b.ToolName
			}
		case e.Kind == session.KindToolResults && e.Msg != nil:
			addErrors(&m, *e.Msg, names)
		case e.Kind == session.KindTurnEnd && e.Turn != nil:
			m.Steps, m.Usage = m.Steps+e.Turn.Steps, budget.Add(m.Usage, turnUsage(e.Turn))
			if e.Turn.Test != model.TestNone {
				m.Tests = append(m.Tests, e.Turn.Test)
			}
		}
	}
	m.Corrections = max(0, m.Turns-1)
	return m
}

func addErrors(m *Metrics, msg model.Message, names map[string]string) {
	for _, b := range msg.Blocks {
		if b.Kind != model.BlockToolResult || !b.IsError {
			continue
		}
		m.ToolErrors++
		if len(m.Errors) < maxErrors {
			m.Errors = append(m.Errors, names[b.ToolID]+": "+clip(b.Text, maxErrorLen))
		}
	}
}

// FirstTurn returns the session's first task and how its turn ended; ok is false when
// the log has no finished first turn. Pure.
func FirstTurn(evs []session.Event) (task string, st TurnStats, ok bool) {
	started := false
	for _, e := range evs {
		switch {
		case e.Kind == session.KindStart && task != "":
			return "", TurnStats{}, false // resumed before the first turn ended: its stats are lost
		case e.Kind == session.KindStart:
			started = true
		case started && task == "" && e.Kind == session.KindUser && e.Msg != nil:
			task = text(*e.Msg)
		case task != "" && e.Kind == session.KindTurnEnd && e.Turn != nil:
			t := e.Turn
			return task, TurnStats{Status: t.Status, Usage: turnUsage(t), Steps: t.Steps, Test: t.Test}, true
		}
	}
	return "", TurnStats{}, false
}

// Weighted is the token count evolve budgets and compares by: cache reads cost a tenth.
func Weighted(u model.Usage) int { return u.Input + u.CacheWrite + u.Output + u.CacheRead/10 }

func text(m model.Message) string {
	var sb strings.Builder
	for _, b := range m.Blocks {
		if b.Kind == model.BlockText {
			sb.WriteString(b.Text)
		}
	}
	return sb.String()
}

// clip cuts s to at most n bytes without splitting a UTF-8 rune.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8Start(s[n]) {
		n--
	}
	return s[:n]
}

func utf8Start(b byte) bool { return b&0xC0 != 0x80 }

// turnUsage is a turn's tokens, its subagents' included.
func turnUsage(t *session.TurnEnd) model.Usage {
	if t.Sub == nil {
		return t.Usage
	}
	return budget.Add(t.Usage, *t.Sub)
}
