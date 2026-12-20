package evolve

import (
	"clicoder/internal/model"
	"clicoder/internal/session"
	"slices"
	"strings"
	"testing"
	"time"
)

var at = time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)

func userEv(s string) session.Event {
	m := model.Message{Role: model.RoleUser, Blocks: []model.Block{{Kind: model.BlockText, Text: s}}}
	return session.Event{Kind: session.KindUser, At: at, Msg: &m}
}

func toolUseEv(id, name string) session.Event {
	b := model.Block{Kind: model.BlockToolUse, ToolID: id, ToolName: name}
	m := model.Message{Role: model.RoleAssistant, Blocks: []model.Block{b}}
	return session.Event{Kind: session.KindAssistant, At: at, Msg: &m}
}

func resultEv(id, text string, isErr bool) session.Event {
	m := model.Message{Role: model.RoleUser, Blocks: []model.Block{
		{Kind: model.BlockToolResult, ToolID: id, Text: text, IsError: isErr},
	}}
	return session.Event{Kind: session.KindToolResults, At: at, Msg: &m}
}

func endEv(st TurnStats) session.Event {
	return session.Event{
		Kind: session.KindTurnEnd, At: at,
		Turn: &session.TurnEnd{Status: st.Status, Usage: st.Usage, Steps: st.Steps, Test: st.Test},
	}
}

func startEv() session.Event {
	return session.Event{Kind: session.KindStart, At: at, Start: &session.Start{Model: "m"}}
}

func TestCollect(t *testing.T) {
	evs := []session.Event{
		startEv(), userEv("fix the bug"), toolUseEv("t1", "shell"), resultEv("t1", "exit 1\nboom", true),
		toolUseEv("t2", "read"), resultEv("t2", "ok", false),
		userEv("[turn-end hook] tests fail"), endEv(TurnStats{
			Status: "done", Usage: model.Usage{Input: 5}, Steps: 3,
			Test: model.TestFail,
		}),
		userEv("no, do it differently"), endEv(TurnStats{
			Status: "done", Usage: model.Usage{Input: 7}, Steps: 2,
			Test: model.TestPass,
		}),
	}
	m := Collect("s1", evs)
	if m.ID != "s1" || m.Turns != 2 || m.Corrections != 1 || m.ToolErrors != 1 || m.Steps != 5 || m.Usage.Input != 12 {
		t.Fatalf("metrics %+v", m)
	}
	if len(m.Errors) != 1 || !strings.HasPrefix(m.Errors[0], "shell: ") {
		t.Fatalf("errors %q", m.Errors)
	}
	if !slices.Equal(m.Tests, []model.TestStatus{model.TestFail, model.TestPass}) {
		t.Fatalf("tests %v", m.Tests)
	}
}

func TestCollectCapsErrors(t *testing.T) {
	evs := []session.Event{startEv(), userEv("q")}
	for range 12 {
		evs = append(evs, toolUseEv("t", "grep"), resultEv("t", strings.Repeat("e", 500), true))
	}
	m := Collect("s", evs)
	if m.ToolErrors != 12 || len(m.Errors) != 10 || len(m.Errors[0]) > len("grep: ")+300 {
		t.Fatalf("errors %d kept %d, first %d bytes", m.ToolErrors, len(m.Errors), len(m.Errors[0]))
	}
}

func TestFirstTurn(t *testing.T) {
	first := TurnStats{Status: "done", Usage: model.Usage{Input: 9}, Steps: 4, Test: model.TestPass}
	evs := []session.Event{startEv(), userEv("task one"), endEv(first), userEv("task two"), endEv(TurnStats{})}
	task, st, ok := FirstTurn(evs)
	if !ok || task != "task one" || st != first {
		t.Fatalf("task %q, stats %+v, ok %v", task, st, ok)
	}
	if _, _, ok := FirstTurn([]session.Event{startEv(), userEv("q")}); ok {
		t.Fatal("no turn end must not be ok")
	}
}

func TestWeighted(t *testing.T) {
	if got := Weighted(model.Usage{Input: 100, CacheWrite: 20, Output: 30, CacheRead: 1000}); got != 250 {
		t.Fatalf("weighted %d", got)
	}
}
