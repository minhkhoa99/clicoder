package main

import (
	"clicoder/internal/agent"
	"clicoder/internal/budget"
	"clicoder/internal/harness"
	"clicoder/internal/model"
	"clicoder/internal/tool"
	"clicoder/internal/tui"
	"context"
	"encoding/json"
	"strconv"
	"strings"
)

// Shell runs a command the user typed after "!": no ask, but the deny list holds. It shows as a tool block,
// and its output goes to the model with the next turn's message.
func (b *tuiBackend) Shell(ctx context.Context, cmd string, emit func(tui.AgentEvent)) tui.TurnEnd {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.shells++
	id := "user-" + strconv.Itoa(b.shells)
	in, _ := json.Marshal(map[string]string{"command": cmd})
	emit(tui.AgentEvent{Kind: tui.AgentTool, ID: id, Tool: "shell", Input: in})
	out, err := b.runShell(ctx, in)
	isErr := err != nil
	if isErr {
		out = err.Error()
	}
	out, _ = budget.Truncate(out, budget.DefaultLimits) // as a tool result is cut for the model
	emit(tui.AgentEvent{Kind: tui.AgentToolEnd, ID: id, Text: out, Err: isErr})
	if ctx.Err() != nil {
		return tui.TurnEnd{Status: b.status(), Note: "[cancelled]"}
	}
	if !isErr {
		b.ran = append(b.ran, "The user ran: "+cmd+"\n"+out)
	}
	return tui.TurnEnd{Status: b.status()}
}

// runShell runs the shell tool unless the harness deny list matches the command.
func (b *tuiBackend) runShell(ctx context.Context, in json.RawMessage) (string, error) {
	h, err := harness.Load(b.cfg.Home, b.cfg.Root)
	if err != nil {
		return "", err
	}
	if agent.Decide(agent.Config{Deny: h.Settings.Deny, Mode: model.PermBypass}, "shell", in) == agent.DecideDeny {
		return "", errDenied
	}
	return tool.Shell{Root: b.cfg.Root}.Run(ctx, in)
}

// ranText is the "!" commands to put before the next message, or "".
func ranText(ran []string) string {
	if len(ran) == 0 {
		return ""
	}
	return strings.Join(ran, "\n\n") + "\n\n"
}
