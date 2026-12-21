package agent

import (
	"clicoder/internal/budget"
	"clicoder/internal/harness"
	"clicoder/internal/model"
	"clicoder/internal/session"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// Spec describes the task tool; the profile enum is the harness's profiles, sorted.
func (t *Task) Spec() model.ToolSpec {
	names, _ := json.Marshal(slices.Sorted(maps.Keys(t.Harness.Profiles))) // []string: cannot fail
	schema := `{"type":"object","additionalProperties":false,"required":["profile","prompt"],"properties":{` +
		`"profile":{"type":"string","enum":` + string(names) + `},"prompt":{"type":"string"}}}`
	return model.ToolSpec{
		Name:        "task",
		Description: "Run a subagent with a profile on a self-contained job; returns only its final reply.",
		Schema:      json.RawMessage(schema),
	}
}

// Run starts a child agent for the profile, runs one turn with prompt and returns its
// final reply. The child gets only tools the parent has, never task itself.
func (t *Task) Run(ctx context.Context, input json.RawMessage) (string, error) {
	var in taskArgs
	if err := json.Unmarshal(input, &in); err != nil || in.Profile == "" || in.Prompt == "" {
		return "", fmt.Errorf("%w: give profile and prompt", ErrBadTask)
	}
	child, err := t.child(in.Profile)
	if err != nil {
		return "", err
	}
	defer func() { _ = child.Log.Close() }() // its last events are flushed by Turn
	link := &session.Link{ID: child.SessionID, Profile: in.Profile}
	ev := session.Event{Kind: session.KindSubagent, At: time.Now().UTC(), Link: link}
	if err := errors.Join(t.Parent.Log.Append(ev), t.Parent.Log.Flush()); err != nil {
		return "", err
	}
	res, err := child.Turn(ctx, ModeNote(child.Cfg.Mode, child.Cfg.Mode, true)+in.Prompt)
	t.Parent.addSub(child.Cfg.Model, res)
	if err != nil {
		return "", fmt.Errorf("subagent %s: %w", child.SessionID, err)
	}
	return res.Text, nil
}

// child builds the subagent for profile name and opens its log.
func (t *Task) child(name string) (*Agent, error) {
	p, ok := t.Harness.Profiles[name]
	if !ok {
		known := strings.Join(slices.Sorted(maps.Keys(t.Harness.Profiles)), ", ")
		return nil, fmt.Errorf("%w: unknown profile %q; available: %s", ErrBadTask, name, known)
	}
	parent := t.Parent
	var names []string
	for _, n := range p.Tools {
		if n != "task" && findIn(parent.Tools, n) != nil && !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("%w: profile %s has no tool this session has", ErrBadTask, name)
	}
	tools, err := t.childTools(names)
	if err != nil {
		return nil, err
	}
	cfg := t.childConfig(p)
	prefix := t.Harness.ProfilePrefix(p, Specs(tools))
	if slices.Contains(names, "skill") {
		prefix.Skills = t.Harness.Skills // the bodies its index lists, as a session pins them
	}
	w, id, err := t.Open(session.Start{
		Model: cfg.Model, Effort: cfg.Effort, HarnessHash: t.Harness.Hash, Cwd: parent.Cwd, Prefix: &prefix,
		TaskBudget: cfg.TaskBudget, Parent: parent.SessionID, Profile: name,
	})
	if err != nil {
		return nil, err
	}
	return &Agent{
		Cfg: cfg, Provider: parent.Provider, Tools: tools, Approver: parent.Approver,
		Sink: childSink{cmp.Or[Sink](t.Sink, parent.Sink)}, Log: w, Prefix: prefix, HarnessHash: t.Harness.Hash,
		Env: parent.Env, Hooks: parent.Hooks, SessionID: id, ParentID: parent.SessionID, Cwd: parent.Cwd,
		Snapshot: parent.Snapshot, shared: parent.grants(),
	}, nil
}

// childTools selects names from the parent's tools; the skill tool is the one built from
// the harness the child's prompt comes from, so its skills match the index it lists.
func (t *Task) childTools(names []string) ([]Tool, error) {
	tools, err := Select(t.Parent.Tools, names)
	if err != nil || t.Skill == nil {
		return tools, err
	}
	for i, tl := range tools {
		if tl.Spec().Name == "skill" {
			tools[i] = t.Skill
		}
	}
	return tools, nil
}

// childConfig is the parent's config with the profile's settings. A different model gets
// its own context window; the task budget defaults to what is left of the parent's turn.
func (t *Task) childConfig(p harness.Profile) Config {
	parent := t.Parent
	cfg := parent.Cfg
	cfg.Model, cfg.Effort = cmp.Or(p.Model, cfg.Model), cmp.Or(p.Effort, cfg.Effort)
	cfg.MaxSteps = cmp.Or(p.MaxSteps, cfg.MaxSteps)
	if cfg.Model != parent.Cfg.Model {
		cfg.Window = budget.Window(cfg.Model, 0)
	}
	switch {
	case p.TaskBudget > 0:
		cfg.TaskBudget = p.TaskBudget
	case cfg.TaskBudget > 0:
		cfg.TaskBudget = max(cfg.TaskBudget-parent.turnOut, minTaskBudget)
	}
	return cfg
}

// addSub charges a subagent's cost to this turn and carries its test status and warnings
// to this turn's band. Its tokens do not lower the parent's task_budget remaining: that
// value is part of the cached prompt, and changing it mid-conversation would miss the cache.
func (a *Agent) addSub(modelID string, res TurnResult) {
	price, ok := budget.Prices[modelID]
	if !ok {
		a.subWarn = "no price for " + modelID + "; its subagent cost is not counted"
	}
	a.subCost += budget.Cost(res.Usage, price)
	a.subUsage = budget.Add(a.subUsage, res.Usage)
	if res.Test != model.TestNone {
		a.lastTest = res.Test
	}
	if res.Warn != "" {
		a.subWarn = "subagent: " + res.Warn
	}
}

// OnText hides the subagent's text: the parent sees only its final reply.
func (childSink) OnText(string) {}

// OnTool shows a subagent's tool call under the task tool.
func (s childSink) OnTool(id, name string, input json.RawMessage) {
	s.Sink.OnTool(id, "task › "+name, input)
}
