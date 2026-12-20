package evolve

import (
	"bytes"
	"clicoder/internal/model"
	"clicoder/internal/session"
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

// A first turn that was cancelled or failed cannot be beaten fairly: no probe may run.
func TestBaselineMustFinish(t *testing.T) {
	for _, status := range []string{"cancelled", "error: boom"} {
		root := evolveRepo(t, nil)
		dir := filepath.Join(root, ".clicoder", "sessions")
		evs, err := session.Read(filepath.Join(dir, "s1.jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		evs[len(evs)-1].Turn.Status = status
		if _, err := writeLog(dir, "s2", shift(evs, time.Hour)); err != nil {
			t.Fatal(err)
		}
		p, f := &scriptProvider{first: candidates(candA)}, &fakeProbe{}
		err = Run(context.Background(), opts(root), deps(p, f, &bytes.Buffer{}))
		if !errors.Is(err, ErrNotReplayable) || p.calls != 0 {
			t.Errorf("%s: err %v, model calls %d", status, err, p.calls)
		}
	}
}

// A session left before any task must not hide the newest real one.
func TestEmptySessionSkipped(t *testing.T) {
	root := evolveRepo(t, nil)
	empty := []session.Event{{Kind: session.KindStart, At: at.Add(time.Hour), Start: &session.Start{Model: "m"}}}
	if _, err := writeLog(filepath.Join(root, ".clicoder", "sessions"), "s2", empty); err != nil {
		t.Fatal(err)
	}
	f := &fakeProbe{stats: map[string]TurnStats{"A": {Status: "done", Usage: model.Usage{Input: 1}, Test: model.TestPass}}}
	p := &scriptProvider{first: candidates(candA)}
	if err := Run(context.Background(), opts(root), deps(p, f, &bytes.Buffer{})); err != nil || len(f.roots) != 1 {
		t.Fatalf("err %v, probes %d", err, len(f.roots))
	}
}

func shift(evs []session.Event, d time.Duration) []session.Event {
	out := make([]session.Event, len(evs))
	for i, e := range evs {
		e.At = e.At.Add(d)
		out[i] = e
	}
	return out
}

// A candidate that hands work to subagents is not cheaper just because their tokens are
// logged apart from the parent's.
func TestFirstTurnCountsSubagents(t *testing.T) {
	end := endEv(TurnStats{Status: "done", Usage: model.Usage{Input: 10}, Steps: 1})
	end.Turn.Sub = &model.Usage{Input: 500}
	_, st, ok := FirstTurn([]session.Event{startEv(), userEv("q"), end})
	if !ok || st.Usage.Input != 510 {
		t.Fatalf("stats %+v", st)
	}
	if m := Collect("s", []session.Event{startEv(), userEv("q"), end}); m.Usage.Input != 510 {
		t.Fatalf("metrics usage %+v", m.Usage)
	}
}
