package main

import (
	"clicoder/internal/agent"
	"clicoder/internal/harness"
	"clicoder/internal/session"
	"clicoder/internal/tool"
	"fmt"
	"io"
	"slices"
)

// pin returns what the session runs with: from its last start event when resuming, since a
// changed prompt or tool list would be a history edit, else from today's harness.
func pin(root string, h harness.Harness, evs []session.Event, out io.Writer) (setup, error) {
	set := tool.NewSet(root)
	all := []agent.Tool{set.Read, set.Grep, set.Edit, set.Shell, tool.Skill{Skills: h.Skills}}
	if st := session.LastStart(evs); st != nil && st.Prefix != nil {
		names := make([]string, 0, len(st.Prefix.Tools))
		for _, t := range st.Prefix.Tools {
			names = append(names, t.Name)
		}
		tools, err := agent.Select(all, names)
		if err != nil {
			return setup{}, fmt.Errorf("resume: %w", err)
		}
		if st.HarnessHash != h.Hash {
			fmt.Fprintf(out, "note: harness changed since this session started; it keeps its own (%s). "+
				"Start a new session to use the new one.\n", st.HarnessHash[:min(6, len(st.HarnessHash))])
		}
		return setup{Prefix: *st.Prefix, Tools: tools, TaskBudget: st.TaskBudget, Hash: st.HarnessHash}, nil
	}
	names := h.Settings.Tools
	if len(h.Skills) == 0 { // an empty skill tool would only cost tokens
		names = slices.DeleteFunc(slices.Clone(names), func(n string) bool { return n == "skill" })
	}
	tools, err := agent.Select(all, names)
	if err != nil {
		return setup{}, fmt.Errorf("harness.json tools: %w", err)
	}
	return setup{Prefix: h.Prefix(agent.Specs(tools)), Tools: tools, TaskBudget: h.Settings.TaskBudget, Hash: h.Hash}, nil
}
