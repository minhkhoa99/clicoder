package agent

import (
	"clicoder/internal/harness"
	"clicoder/internal/hook"
	"clicoder/internal/model"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestPreStepBlockReasonReachesModel(t *testing.T) {
	block := func(context.Context, hook.Payload) hook.Result { return hook.Result{Block: true, Reason: "frozen"} }
	a, _, _ := hooked(t, &fakeProvider{}, on{hook.PreStep, block})
	if _, err := a.Turn(context.Background(), "q"); !errors.Is(err, ErrBlocked) {
		t.Fatalf("err = %v", err)
	}
	if got := textOf(a.History[len(a.History)-1]); !strings.Contains(got, "frozen") {
		t.Fatalf("closing note %q", got)
	}
}

// childTest runs a subagent whose shell run is a passing test.
func TestChildTestStatusReachesParent(t *testing.T) {
	ps := map[string]harness.Profile{"t": {Tools: []string{"shell"}, MaxSteps: 5}}
	p := &fakeProvider{resps: []model.Response{
		taskCall("t", "run tests"), shellCall("s1", "go test ./..."),
		text("passed"), text("done"),
	}}
	a, _, _ := taskAgent(t, p, ps)
	var ins []string
	a.Tools = append(a.Tools, &seqTool{name: "shell", outs: []string{"exit 0\nok"}, ins: &ins})
	a.Cfg.Test = []string{"go test*"}
	res, err := a.Turn(context.Background(), "q")
	if err != nil || res.Test != model.TestPass {
		t.Fatalf("test %v, err %v", res.Test, err)
	}
}

func TestUnknownChildModelWarns(t *testing.T) {
	ps := map[string]harness.Profile{"x": {Tools: []string{"read"}, Model: "claude-new-9", MaxSteps: 5}}
	p := &fakeProvider{resps: []model.Response{taskCall("x", "go"), text("found"), text("done")}}
	a, _, _ := taskAgent(t, p, ps)
	a.Cfg.Window = 1_000_000
	res, err := a.Turn(context.Background(), "q")
	if err != nil || !strings.Contains(res.Warn, "claude-new-9") {
		t.Fatalf("warn %q, err %v", res.Warn, err)
	}
}

func TestChildWindowFollowsItsModel(t *testing.T) {
	ps := map[string]harness.Profile{"x": {Tools: []string{"read"}, Model: "claude-new-9", MaxSteps: 5}}
	task := &Task{Harness: harness.Harness{Profiles: ps}, Open: (&childLogs{dir: t.TempDir()}).open}
	a, _ := newAgent(t, &fakeProvider{}, fakeTool{name: "read"}, task)
	a.Cfg.Window, task.Parent = 1_000_000, a
	child, err := task.child("x")
	closeChild(t, child)
	if err != nil || child.Cfg.Window != 200_000 {
		t.Fatalf("child window %d, err %v", child.Cfg.Window, err)
	}
}

func TestChildBudgetIsWhatIsLeft(t *testing.T) {
	task := &Task{Harness: harness.Harness{Profiles: explore}, Open: (&childLogs{dir: t.TempDir()}).open}
	a, _ := newAgent(t, &fakeProvider{}, fakeTool{name: "read"}, task)
	a.Cfg.TaskBudget, a.turnOut, task.Parent = 100_000, 30_000, a
	child, err := task.child("explore")
	closeChild(t, child)
	if err != nil || child.Cfg.TaskBudget != 70_000 {
		t.Fatalf("child budget %d, err %v", child.Cfg.TaskBudget, err)
	}
	a.turnOut = 95_000
	child, _ = task.child("explore")
	closeChild(t, child)
	if child.Cfg.TaskBudget != 20_000 {
		t.Fatalf("child budget near the end %d, want the API minimum", child.Cfg.TaskBudget)
	}
}

// skillTool serves fixed skill text.
type skillTool struct{ body string }

func (s skillTool) Spec() model.ToolSpec { return fakeTool{name: "skill"}.Spec() }

func (s skillTool) Run(context.Context, json.RawMessage) (string, error) { return s.body, nil }

func TestChildSkillsMatchItsIndex(t *testing.T) {
	h := harness.Harness{
		Profiles: map[string]harness.Profile{"s": {Tools: []string{"skill"}, MaxSteps: 5}},
		Skills:   map[string]string{"a": "today"},
	}
	task := &Task{Harness: h, Skill: skillTool{"today"}, Open: (&childLogs{dir: t.TempDir()}).open}
	a, _ := newAgent(t, &fakeProvider{}, skillTool{"pinned"}, task)
	task.Parent = a
	child, err := task.child("s")
	closeChild(t, child)
	if err != nil {
		t.Fatal(err)
	}
	out, _ := child.Tools[0].Run(context.Background(), nil)
	if out != "today" || child.Prefix.Skills["a"] != "today" {
		t.Fatalf("child skill %q, pinned %v", out, child.Prefix.Skills)
	}
}

// closeChild closes a child's log so Windows can remove the temp dir.
func closeChild(t *testing.T, a *Agent) {
	t.Helper()
	if a != nil {
		t.Cleanup(func() { _ = a.Log.Close() })
	}
}
