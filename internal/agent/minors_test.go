package agent

import (
	"clicoder/internal/model"
	"clicoder/internal/session"
	"context"
	"errors"
	"testing"
)

func TestSelectRejectsDuplicates(t *testing.T) {
	all := []Tool{fakeTool{name: "read"}}
	if _, err := Select(all, []string{"read", "read"}); !errors.Is(err, ErrDuplicateTool) {
		t.Fatalf("err = %v", err)
	}
}

func metaSeries(t *testing.T, path string) []int {
	t.Helper()
	evs, err := session.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []int
	for _, e := range evs {
		if e.Kind == session.KindRequestMeta {
			out = append(out, e.Meta.Series)
		}
	}
	return out
}

func TestSeriesCountsOnlyCompactions(t *testing.T) {
	refused := text("no")
	refused.Stop = model.StopRefusal
	first := &fakeProvider{resps: []model.Response{text("first")}}
	a, path, _ := compactAgent(t, &fakeProvider{resps: []model.Response{refused, text("ok")}}, first)
	if _, err := a.Turn(context.Background(), "q2"); err != nil {
		t.Fatal(err)
	}
	s := metaSeries(t, path)
	if last := s[len(s)-1]; last != 0 || a.Series != 0 {
		t.Fatalf("series after a failed compaction: meta %v, agent %d", s, a.Series)
	}
	a.Series = 3 // as restored from a log with three compactions
	a.Used = 0
	a.Provider = &fakeProvider{resps: []model.Response{text("ok")}}
	if _, err := a.Turn(context.Background(), "q3"); err != nil {
		t.Fatal(err)
	}
	if s = metaSeries(t, path); s[len(s)-1] != 3 {
		t.Fatalf("meta series %v, want last 3", s)
	}
}

func TestFailedCompactionLogsPrompt(t *testing.T) {
	first := &fakeProvider{resps: []model.Response{text("first")}}
	p := &failOnce{fakeProvider: fakeProvider{resps: []model.Response{text("ok")}}, err: errors.New("down")}
	a, path, _ := compactAgent(t, p, first)
	if _, err := a.Turn(context.Background(), "q2"); err != nil {
		t.Fatal(err)
	}
	evs, _ := session.Read(path)
	for _, e := range evs {
		if e.Compact != nil && e.Compact.Prompt == compactPrompt && e.Kind == session.KindDiscarded {
			return
		}
	}
	t.Fatal("failed compaction request not logged")
}

func TestFailedCompactionBacksOff(t *testing.T) {
	refused := text("no")
	refused.Stop = model.StopRefusal
	big := text("ok")
	big.Usage = model.Usage{Input: 800_000}
	first := &fakeProvider{resps: []model.Response{text("first")}}
	p := &fakeProvider{resps: []model.Response{refused, big, big, text("S"), text("ok")}}
	a, _, _ := compactAgent(t, p, first)
	for _, q := range []string{"q2", "q3"} { // q2: compaction fails; q3: no retry at the same size
		if _, err := a.Turn(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}
	if len(p.reqs) != 3 {
		t.Fatalf("%d requests, want 3 (no retry at an unchanged size)", len(p.reqs))
	}
	a.Used = 900_000 // grew past the back-off
	if _, err := a.Turn(context.Background(), "q4"); err != nil {
		t.Fatal(err)
	}
	if len(a.History) == 0 || textOf(a.History[0]) != summaryLead+"S" {
		t.Fatal("no compaction after the context grew")
	}
}

func TestTaskBudgetCarriesAcrossCompaction(t *testing.T) {
	big := toolUses("t1")
	big.Usage = model.Usage{Input: 800_000, Output: 1000}
	p := &fakeProvider{resps: []model.Response{big, text("S"), text("done")}}
	a, _ := newAgent(t, p, fakeTool{name: "read", out: "x"})
	a.Cfg.Window, a.Cfg.TaskBudget = 1_000_000, 50_000
	if _, err := a.Turn(context.Background(), "q"); err != nil {
		t.Fatal(err)
	}
	if p.reqs[0].TaskRemaining != 0 || p.reqs[2].TaskRemaining != 50_000-1005 {
		t.Fatalf("remaining %d then %d", p.reqs[0].TaskRemaining, p.reqs[2].TaskRemaining)
	}
}
