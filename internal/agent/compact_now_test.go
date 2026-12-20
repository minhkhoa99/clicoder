package agent

import (
	"clicoder/internal/model"
	"clicoder/internal/session"
	"context"
	"errors"
	"strings"
	"testing"
)

func TestCompactNow(t *testing.T) {
	p := &fakeProvider{resps: []model.Response{text("first"), text("S")}}
	a, _ := newAgent(t, p)
	if _, err := a.Turn(context.Background(), "q1"); err != nil {
		t.Fatal(err)
	}
	a.Cfg.Window = 0 // automatic compaction off: Compact still runs
	res, err := a.Compact(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ask := p.reqs[1].Messages
	if textOf(ask[len(ask)-1]) != compactPrompt {
		t.Fatalf("compaction request %+v", ask)
	}
	if len(a.History) != 1 || !strings.HasPrefix(textOf(a.History[0]), summaryLead) || res.Usage.Output == 0 {
		t.Fatalf("history %+v usage %+v", a.History, res.Usage)
	}
}

func TestCompactEmpty(t *testing.T) {
	a, _ := newAgent(t, &fakeProvider{})
	if _, err := a.Compact(context.Background()); !errors.Is(err, ErrNothingToCompact) {
		t.Fatal(err)
	}
}

func TestModeNote(t *testing.T) {
	plan := "[Plan mode: read-only. Explore and reply with a plan; do not edit files.]\n"
	build := "[Build mode: you may edit files and run commands.]\n"
	cases := []struct {
		prev, cur model.PermMode
		first     bool
		want      string
	}{
		{model.PermAsk, model.PermPlan, false, plan},
		{model.PermPlan, model.PermAsk, false, build},
		{model.PermPlan, model.PermBypass, false, build},
		{model.PermAsk, model.PermAutoEdit, false, ""},
		{model.PermPlan, model.PermPlan, false, ""},
		{model.PermPlan, model.PermPlan, true, plan},
		{model.PermPlan, model.PermAsk, true, ""},
	}
	for _, c := range cases {
		if got := ModeNote(c.prev, c.cur, c.first); got != c.want {
			t.Errorf("%v→%v first=%v: %q", c.prev, c.cur, c.first, got)
		}
	}
}

func TestTaskInPlanGetsNote(t *testing.T) {
	p := &fakeProvider{resps: []model.Response{taskCall("explore", "find X"), text("found"), text("done")}}
	a, _, logs := taskAgent(t, p, explore)
	a.Cfg.Mode = model.PermPlan
	if _, err := a.Turn(context.Background(), "q"); err != nil {
		t.Fatal(err)
	}
	first := textOf(session.Derive(logs.read(t, 0))[0])
	if !strings.HasPrefix(first, "[Plan mode: read-only.") || !strings.HasSuffix(first, "find X") {
		t.Fatalf("child's first message %q", first)
	}
}
