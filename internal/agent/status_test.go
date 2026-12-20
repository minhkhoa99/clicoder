package agent

import (
	"clicoder/internal/model"
	"clicoder/internal/session"
	"context"
	"testing"
)

// A turn that ended without a usable reply must not log "done": evolve treats "done" as
// finished work and could adopt a harness that makes the model refuse or stop early.
func TestTurnStatusNamesNoReply(t *testing.T) {
	refused := model.Response{Stop: model.StopRefusal, Message: model.Message{Role: model.RoleAssistant}}
	cut := text("half")
	cut.Stop = model.StopMaxTokens
	empty := model.Response{Stop: model.StopEndTurn, Message: model.Message{Role: model.RoleAssistant}}
	tests := []struct {
		resp model.Response
		want string
	}{
		{text("ok"), "done"}, {refused, "refused"}, {cut, "max_tokens"}, {empty, "empty"},
	}
	for _, tt := range tests {
		a, log := newAgent(t, &fakeProvider{resps: []model.Response{tt.resp}})
		_, _ = a.Turn(context.Background(), "q")
		if err := a.Log.Flush(); err != nil {
			t.Fatal(err)
		}
		evs, err := session.Read(log)
		if err != nil {
			t.Fatal(err)
		}
		if end := evs[len(evs)-1]; end.Kind != session.KindTurnEnd || end.Turn.Status != tt.want {
			t.Errorf("want %s, got %+v", tt.want, end.Turn)
		}
	}
}

// Subagent tokens go into the turn's log, so evolve compares whole turns, children included.
func TestTurnEndLogsSubagentUsage(t *testing.T) {
	child := text("found")
	child.Usage = model.Usage{Input: 700, Output: 100}
	p := &fakeProvider{resps: []model.Response{taskCall("explore", "go"), child, text("done")}}
	a, log, _ := taskAgent(t, p, explore)
	res, err := a.Turn(context.Background(), "q")
	if err != nil || res.SubUsage != child.Usage {
		t.Fatalf("sub usage %+v, err %v", res.SubUsage, err)
	}
	if err := a.Log.Flush(); err != nil {
		t.Fatal(err)
	}
	evs, err := session.Read(log)
	if err != nil {
		t.Fatal(err)
	}
	if end := evs[len(evs)-1]; end.Turn == nil || end.Turn.Sub == nil || *end.Turn.Sub != child.Usage {
		t.Fatalf("turn end %+v", end.Turn)
	}
}
