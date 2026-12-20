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
// changed prompt, tool list or skill body would be a history edit, else from today's harness.
func pin(root string, h harness.Harness, evs []session.Event, out io.Writer) (setup, error) {
	set := tool.NewSet(root)
	all := func(skills map[string]string) []agent.Tool {
		return []agent.Tool{set.Read, set.Grep, set.Edit, set.Shell, tool.Skill{Skills: skills}}
	}
	if st := session.LastStart(evs); st != nil && st.Prefix != nil {
		names := make([]string, 0, len(st.Prefix.Tools))
		for _, t := range st.Prefix.Tools {
			names = append(names, t.Name)
		}
		skills := st.Prefix.Skills
		if skills == nil { // logs from before skills were pinned
			skills = h.Skills
		}
		tools, err := agent.Select(all(skills), names)
		if err != nil {
			return setup{}, fmt.Errorf("resume: %w", err)
		}
		if st.HarnessHash != h.Hash {
			fmt.Fprintf(out, "note: harness changed since this session started; it keeps its prompt, tools and "+
				"skills (%s), permissions follow the new one. Start a new session for the rest.\n",
				st.HarnessHash[:min(6, len(st.HarnessHash))])
		}
		return setup{Prefix: *st.Prefix, Tools: tools, TaskBudget: st.TaskBudget, Hash: st.HarnessHash}, nil
	}
	return fresh(h, all(h.Skills))
}

// fresh pins today's harness for a new session.
func fresh(h harness.Harness, all []agent.Tool) (setup, error) {
	names := h.Settings.Tools
	if len(h.Skills) == 0 { // an empty skill tool would only cost tokens
		names = slices.DeleteFunc(slices.Clone(names), func(n string) bool { return n == "skill" })
	}
	tools, err := agent.Select(all, names)
	if err != nil {
		return setup{}, fmt.Errorf("harness.json tools: %w", err)
	}
	p := h.Prefix(agent.Specs(tools))
	if slices.Contains(names, "skill") {
		p.Skills = h.Skills
	}
	return setup{Prefix: p, Tools: tools, TaskBudget: h.Settings.TaskBudget, Hash: h.Hash}, nil
}
