package agent

import (
	"clicoder/internal/budget"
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
	res, err := child.Turn(ctx, in.Prompt)
	t.Parent.addSub(child.Cfg.Model, res.Usage)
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
	tools, err := Select(parent.Tools, names)
	if err != nil {
		return nil, err
	}
	cfg := parent.Cfg
	cfg.Model, cfg.Effort = cmp.Or(p.Model, cfg.Model), cmp.Or(p.Effort, cfg.Effort)
	cfg.TaskBudget, cfg.MaxSteps = cmp.Or(p.TaskBudget, cfg.TaskBudget), cmp.Or(p.MaxSteps, cfg.MaxSteps)
	prefix := t.Harness.ProfilePrefix(p, Specs(tools))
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
	}, nil
}

// addSub charges a subagent's cost to this turn. Its tokens do not lower the parent's
// task_budget remaining: that value is part of the cached prompt, and changing it mid-
// conversation would miss the cache for the whole history.
func (a *Agent) addSub(modelID string, u model.Usage) {
	a.subCost += budget.Cost(u, budget.Prices[modelID])
}

// OnText hides the subagent's text: the parent sees only its final reply.
func (childSink) OnText(string) {}

// OnTool shows a subagent's tool call under the task tool.
func (s childSink) OnTool(name string, input json.RawMessage) { s.Sink.OnTool("task › "+name, input) }
