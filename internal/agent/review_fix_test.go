package agent

import (
	"clicoder/internal/model"
	"clicoder/internal/session"
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

// checkSystemPlacement asserts the API rule: a system message is last or followed by an assistant turn.
func checkSystemPlacement(t *testing.T, msgs []model.Message) {
	t.Helper()
	for i, m := range msgs {
		if m.Role == model.RoleSystem && i+1 < len(msgs) && msgs[i+1].Role != model.RoleAssistant {
			t.Fatalf("system message %d is followed by %v", i, msgs[i+1].Role)
		}
	}
}

func TestFailedFirstStepClosesEnv(t *testing.T) {
	refused := text("no")
	refused.Stop = model.StopRefusal
	for name, p := range map[string]Provider{
		"provider error": &failOnce{fakeProvider: fakeProvider{resps: []model.Response{text("ok")}}, err: errors.New("529")},
		"refusal":        &fakeProvider{resps: []model.Response{refused, text("ok")}},
	} {
		t.Run(name, func(t *testing.T) {
			a, _ := newAgent(t, &fakeProvider{})
			a.Provider, a.Env = p, func() string { return "E" }
			_, _ = a.Turn(context.Background(), "q1")
			if _, err := a.Turn(context.Background(), "q2"); err != nil {
				t.Fatal(err)
			}
			checkSystemPlacement(t, a.History)
		})
	}
}

func TestCompactionRejectsUnfinishedSummary(t *testing.T) {
	blocks := []model.Block{{Kind: model.BlockText, Text: "Let me check first."}, toolUses("t1").Message.Blocks[0]}
	preamble := model.Response{Stop: model.StopToolUse, Message: model.Message{Role: model.RoleAssistant, Blocks: blocks}}
	cut := text("partial")
	cut.Stop = model.StopOther
	for name, resp := range map[string]model.Response{"preamble + tool_use": preamble, "stop other": cut} {
		t.Run(name, func(t *testing.T) {
			first := &fakeProvider{resps: []model.Response{text("first")}}
			a, _, _ := compactAgent(t, &fakeProvider{resps: []model.Response{resp, text("ok")}}, first)
			res, err := a.Turn(context.Background(), "q2")
			if err != nil || !strings.HasPrefix(res.Warn, "compaction failed") || len(a.History) != 4 {
				t.Fatalf("res %+v, err %v, history %d", res, err, len(a.History))
			}
		})
	}
}

// A turn that fills the window between steps compacts before the next step, not at the next turn.
func TestCompactionBetweenSteps(t *testing.T) {
	big := toolUses("t1")
	big.Usage = model.Usage{Input: 800_000}
	p := &fakeProvider{resps: []model.Response{big, text("S"), text("done")}}
	a, path := newAgent(t, p, fakeTool{name: "read", out: "x"})
	a.Cfg.Window = 1_000_000
	res, err := a.Turn(context.Background(), "q")
	if err != nil || res.Text != "done" {
		t.Fatalf("res %+v, err %v", res, err)
	}
	last := p.reqs[2].Messages
	if len(last) != 1 || !strings.HasPrefix(textOf(last[0]), summaryLead) {
		t.Fatalf("step after compaction sent %+v", last)
	}
	evs, err := session.Read(path)
	if err != nil || !reflect.DeepEqual(session.Derive(evs), a.History) {
		t.Fatalf("log does not derive history: %v", err)
	}
}
