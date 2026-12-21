package agent

import (
	"clicoder/internal/model"
	"clicoder/internal/session"
	"context"
	"encoding/json"
	"testing"
)

// logTool is an edit tool that reads its own session log when it runs.
type logTool struct {
	path string
	seen *[]session.EventKind
}

func (l logTool) Spec() model.ToolSpec {
	return model.ToolSpec{Name: "edit", Description: "fake", Schema: json.RawMessage(`{}`)}
}

func (l logTool) Run(context.Context, json.RawMessage) (string, error) {
	evs, err := session.Read(l.path)
	for _, e := range evs {
		*l.seen = append(*l.seen, e.Kind)
	}
	return "edited", err
}

func snapshotOf(name string, in json.RawMessage) (model.FileBefore, bool) {
	if name != "edit" {
		return model.FileBefore{}, false
	}
	return model.FileBefore{Path: "/p/" + name, Content: in, Existed: true}, true
}

func TestRunCallLogsFileBefore(t *testing.T) {
	var seen []session.EventKind
	p := &fakeProvider{resps: []model.Response{uses("edit", editIn("a"), "read", json.RawMessage(`{}`)), text("ok")}}
	a, path := newAgent(t, p, fakeTool{name: "read", out: "x"})
	a.Tools = append(a.Tools, logTool{path: path, seen: &seen})
	a.Snapshot = snapshotOf
	if _, err := a.Turn(context.Background(), "q"); err != nil {
		t.Fatal(err)
	}
	if len(seen) == 0 || seen[len(seen)-1] != session.KindFileBefore {
		t.Fatal("the file is kept before the edit runs:", seen)
	}
	n := 0
	for _, k := range kinds(t, path) {
		if k == session.KindFileBefore {
			n++
		}
	}
	if n != 1 {
		t.Fatal("one edit, one record:", n)
	}
}

func TestDeniedEditLogsNoFileBefore(t *testing.T) {
	p := &fakeProvider{resps: []model.Response{uses("edit", editIn("a")), text("ok")}}
	a, path := newAgent(t, p, fakeTool{name: "edit", out: "edited"})
	a.Snapshot, a.Cfg.Mode = snapshotOf, model.PermPlan
	if _, err := a.Turn(context.Background(), "q"); err != nil {
		t.Fatal(err)
	}
	for _, k := range kinds(t, path) {
		if k == session.KindFileBefore {
			t.Fatal("a refused edit changes nothing")
		}
	}
}

func TestChildInheritsSnapshot(t *testing.T) {
	a, _, _ := taskAgent(t, &fakeProvider{}, explore)
	a.Snapshot = snapshotOf
	task := a.Tools[1].(*Task)
	c, err := task.child("explore")
	if err == nil {
		t.Cleanup(func() { _ = c.Log.Close() })
	}
	if err != nil || c.Snapshot == nil {
		t.Fatal("the subagent keeps files too", err)
	}
}
