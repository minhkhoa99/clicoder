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
	task := &agent.Task{Harness: h, Skill: tool.Skill{Skills: h.Skills}}
	all := func(skills map[string]string) []agent.Tool {
		return []agent.Tool{set.Read, set.Grep, set.Glob, set.Edit, set.Write, set.Shell, tool.Skill{Skills: skills}, task}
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
		s := setup{Prefix: *st.Prefix, Tools: tools, TaskBudget: st.TaskBudget, Hash: st.HarnessHash}
		return withTask(s, task), nil
	}
	s, err := fresh(h, all(h.Skills))
	return withTask(s, task), err
}

// withTask keeps the task tool in s when the session's tools include it.
func withTask(s setup, task *agent.Task) setup {
	for _, t := range s.Tools {
		if t == agent.Tool(task) {
			s.Task = task
		}
	}
	return s
}

// fresh pins today's harness for a new session.
func fresh(h harness.Harness, all []agent.Tool) (setup, error) {
	names := h.Settings.Tools
	names = slices.DeleteFunc(slices.Clone(names), func(n string) bool {
		// an empty skill or task tool would only cost tokens
		return n == "skill" && len(h.Skills) == 0 || n == "task" && len(h.Profiles) == 0
	})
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
