package agent

import (
	"clicoder/internal/harness"
	"clicoder/internal/model"
	"clicoder/internal/session"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
)

// taskCall is a model reply that calls the task tool.
func taskCall(profile, prompt string) model.Response {
	in, _ := json.Marshal(map[string]string{"profile": profile, "prompt": prompt})
	return model.Response{Stop: model.StopToolUse, Message: model.Message{Role: model.RoleAssistant, Blocks: []model.Block{
		{Kind: model.BlockToolUse, ToolID: "k1", ToolName: "task", Input: in},
	}}}
}

// childLogs opens child sessions in dir and remembers their ids.
type childLogs struct {
	dir string
	mu  sync.Mutex
	ids []string
}

func (c *childLogs) open(st session.Start) (*session.Writer, string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	id := "child" + string(rune('0'+len(c.ids)))
	w, err := session.Open(c.dir, id)
	if err != nil {
		return nil, "", err
	}
	c.ids = append(c.ids, id)
	return w, id, w.Append(session.Event{Kind: session.KindStart, Start: &st})
}

func (c *childLogs) read(t *testing.T, i int) []session.Event {
	t.Helper()
	evs, err := session.Read(filepath.Join(c.dir, c.ids[i]+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	return evs
}

// taskAgent builds a parent with tools read and task, and profiles from ps.
func taskAgent(t *testing.T, p Provider, ps map[string]harness.Profile) (*Agent, string, *childLogs) {
	t.Helper()
	logs := &childLogs{dir: t.TempDir()}
	h, err := harness.Load("", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h.Profiles = ps
	task := &Task{Harness: h, Open: logs.open}
	a, path := newAgent(t, &fakeProvider{}, fakeTool{name: "read", out: "x"}, task)
	a.Provider, a.SessionID = p, "parent"
	task.Parent = a
	return a, path, logs
}

var explore = map[string]harness.Profile{"explore": {Tools: []string{"read", "grep"}, Effort: "low", MaxSteps: 5}}

func toolNames(r model.Request) []string {
	var out []string
	for _, s := range r.Tools {
		out = append(out, s.Name)
	}
	return out
}

func TestTaskReturnsFinalReply(t *testing.T) {
	p := &fakeProvider{resps: []model.Response{taskCall("explore", "find X"), text("found at a.go:3"), text("done")}}
	a, path, logs := taskAgent(t, p, explore)
	if _, err := a.Turn(context.Background(), "q"); err != nil {
		t.Fatal(err)
	}
	if r := lastResult(a); r.IsError || r.Text != "found at a.go:3" {
		t.Fatalf("task result %+v", r)
	}
	evs, _ := session.Read(path)
	var links []session.Link
	for _, e := range evs {
		if e.Kind == session.KindSubagent {
			links = append(links, *e.Link)
		}
	}
	child := logs.read(t, 0)
	if len(links) != 1 || links[0] != (session.Link{ID: logs.ids[0], Profile: "explore"}) {
		t.Fatalf("links %+v", links)
	}
	if st := child[0].Start; st.Parent != "parent" || st.Profile != "explore" || st.Effort != "low" {
		t.Fatalf("child start %+v", st)
	}
	if got := session.Derive(child); len(got) != 2 || textOf(got[0]) != "find X" {
		t.Fatalf("child history %+v", got)
	}
	if !reflect.DeepEqual(session.Derive(evs), a.History) || len(a.History) != 4 {
		t.Fatalf("parent history has %d messages", len(a.History))
	}
}

func TestTaskNarrowsTools(t *testing.T) {
	ps := map[string]harness.Profile{
		"wide": {Tools: []string{"read", "shell", "task"}, MaxSteps: 5},
		"none": {Tools: []string{"shell"}, MaxSteps: 5},
	}
	p := &fakeProvider{resps: []model.Response{taskCall("wide", "go"), text("ok"), taskCall("none", "go"), text("done")}}
	a, _, _ := taskAgent(t, p, ps)
	if _, err := a.Turn(context.Background(), "q"); err != nil {
		t.Fatal(err)
	}
	if got := toolNames(p.reqs[1]); !slices.Equal(got, []string{"read"}) {
		t.Fatalf("child tools %v", got)
	}
	if r := lastResult(a); !r.IsError || !strings.Contains(r.Text, "none") {
		t.Fatalf("no-tools result %+v", r)
	}
}

func TestTaskUnknownProfile(t *testing.T) {
	p := &fakeProvider{resps: []model.Response{taskCall("ghost", "go"), text("done")}}
	a, _, _ := taskAgent(t, p, explore)
	if _, err := a.Turn(context.Background(), "q"); err != nil {
		t.Fatal(err)
	}
	if r := lastResult(a); !r.IsError || !strings.Contains(r.Text, "ghost") {
		t.Fatalf("result %+v", r)
	}
}

func TestTaskCostCounts(t *testing.T) {
	child := text("found")
	child.Usage = model.Usage{Output: 100}
	p := &fakeProvider{resps: []model.Response{taskCall("explore", "go"), child, text("done")}}
	a, _, _ := taskAgent(t, p, explore)
	a.Cfg.TaskBudget = 50000
	res, err := a.Turn(context.Background(), "q")
	if err != nil || res.SubCost <= 0 || res.Usage.Output != 5 {
		t.Fatalf("sub cost %v, parent usage %+v, err %v", res.SubCost, res.Usage, err)
	}
	// remaining is part of the cached prompt: a subagent must not change it mid-conversation.
	if got := p.reqs[2].TaskRemaining; got != 0 {
		t.Fatalf("parent remaining after child = %d", got)
	}
}

// cancelOnChild cancels the turn when the child (a request without the task tool) calls.
type cancelOnChild struct {
	fakeProvider
	cancel context.CancelFunc
}

func (c *cancelOnChild) Stream(ctx context.Context, r model.Request, on func(string)) (model.Response, error) {
	if !slices.Contains(toolNames(r), "task") {
		c.cancel()
		return model.Response{}, ctx.Err()
	}
	return c.fakeProvider.Stream(ctx, r, on)
}

func TestTaskCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	p := &cancelOnChild{fakeProvider: fakeProvider{resps: []model.Response{taskCall("explore", "go")}}, cancel: cancel}
	a, path, logs := taskAgent(t, p, explore)
	_, err := a.Turn(ctx, "q")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if r := lastResult(a); r.Text != "cancelled" {
		t.Fatalf("task result %+v", r)
	}
	child := logs.read(t, 0)
	if end := child[len(child)-1]; end.Kind != session.KindTurnEnd || end.Turn.Status != "cancelled" {
		t.Fatalf("child log ends with %+v", end)
	}
	evs, _ := session.Read(path)
	if !reflect.DeepEqual(session.Derive(evs), a.History) {
		t.Fatal("parent log does not derive history")
	}
}

func TestTaskSpecEnum(t *testing.T) {
	ps := map[string]harness.Profile{"zeta": {}, "alpha": {}}
	spec := (&Task{Harness: harness.Harness{Profiles: ps}}).Spec()
	var schema struct {
		Properties struct {
			Profile struct {
				Enum []string `json:"enum"`
			} `json:"profile"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(spec.Schema, &schema); err != nil {
		t.Fatal(err)
	}
	if spec.Name != "task" || !slices.Equal(schema.Properties.Profile.Enum, []string{"alpha", "zeta"}) {
		t.Fatalf("spec %+v", spec)
	}
	if n := len(strings.Fields(spec.Description)); n > 25 {
		t.Fatalf("description has %d words", n)
	}
}
