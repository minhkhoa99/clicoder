package agent

import (
	"bytes"
	"clicoder/internal/model"
	"clicoder/internal/session"
	"context"
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// failOnce fails its first call with err, then answers like fakeProvider.
type failOnce struct {
	fakeProvider
	err   error
	calls int
}

func (f *failOnce) Stream(ctx context.Context, r model.Request, onText func(string)) (model.Response, error) {
	f.calls++
	if f.calls == 1 {
		return model.Response{}, f.err
	}
	return f.fakeProvider.Stream(ctx, r, onText)
}

// compactAgent runs one ordinary turn, then marks the context as nearly full.
func compactAgent(t *testing.T, p Provider, first *fakeProvider) (*Agent, string, []byte) {
	t.Helper()
	a, path := newAgent(t, first)
	if _, err := a.Turn(context.Background(), "q1"); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	a.Provider, a.Cfg.Window, a.Used = p, 1_000_000, 800_000
	return a, path, before
}

func TestCompactionStartsFreshConversation(t *testing.T) {
	p := &fakeProvider{resps: []model.Response{text("first"), text("S"), text("ok")}}
	a, path, before := compactAgent(t, p, p)
	res, err := a.Turn(context.Background(), "q2")
	if err != nil || res.Text != "ok" || res.Warn != "" {
		t.Fatalf("res %+v, err %v", res, err)
	}
	ask := p.reqs[1].Messages
	if last := ask[len(ask)-1]; last.Role != model.RoleUser || textOf(last) != compactPrompt || len(ask) != 3 {
		t.Fatalf("compaction request messages = %+v", ask)
	}
	got := p.reqs[2].Messages
	if len(got) != 2 || textOf(got[0]) != "Summary of the earlier conversation:\nS" || textOf(got[1]) != "q2" {
		t.Fatalf("fresh conversation = %+v", got)
	}
	if res.Usage.Output != 10 || a.Used == 800_000 {
		t.Fatalf("usage %+v, Used %d", res.Usage, a.Used)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.HasPrefix(after, before) {
		t.Fatal("earlier log lines changed")
	}
	evs, err := session.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(session.Derive(evs), a.History) || !slices.Contains(kinds(t, path), session.KindCompaction) {
		t.Fatal("log does not derive the agent's history")
	}
}

func TestNoCompactionBelowThreshold(t *testing.T) {
	p := &fakeProvider{resps: []model.Response{text("first"), text("ok")}}
	a, _, _ := compactAgent(t, p, p)
	a.Used = 700_000
	if _, err := a.Turn(context.Background(), "q2"); err != nil || len(p.reqs) != 2 {
		t.Fatalf("requests %d, err %v", len(p.reqs), err)
	}
}

func TestCompactionFailureKeepsHistory(t *testing.T) {
	refused := text("no")
	refused.Stop = model.StopRefusal
	empty := model.Response{Stop: model.StopEndTurn, Message: model.Message{Role: model.RoleAssistant}}
	tests := []struct {
		name string
		resp *model.Response // nil: the provider fails
	}{{"refusal", &refused}, {"empty", &empty}, {"tool_use only", ptr(toolUses("t1"))}, {"provider error", nil}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			first := &fakeProvider{resps: []model.Response{text("first")}}
			var p Provider = &failOnce{fakeProvider: fakeProvider{resps: []model.Response{text("ok")}}, err: errors.New("down")}
			if tt.resp != nil {
				p = &fakeProvider{resps: []model.Response{*tt.resp, text("ok")}}
			}
			a, path, _ := compactAgent(t, p, first)
			res, err := a.Turn(context.Background(), "q2")
			if err != nil || res.Text != "ok" || !strings.HasPrefix(res.Warn, "compaction failed") {
				t.Fatalf("res %+v, err %v", res, err)
			}
			if len(a.History) != 4 || slices.Contains(kinds(t, path), session.KindCompaction) {
				t.Fatalf("history %d messages", len(a.History))
			}
			checkValidHistory(t, a.History)
		})
	}
}

func TestCompactionCancelled(t *testing.T) {
	first := &fakeProvider{resps: []model.Response{text("first")}}
	a, _, _ := compactAgent(t, &blockingProvider{}, first)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(20*time.Millisecond, cancel)
	if res, err := a.Turn(ctx, "q2"); !errors.Is(err, context.Canceled) || res.Sent {
		t.Fatalf("err = %v, sent %v", err, res.Sent)
	}
	checkValidHistory(t, a.History)
}

func ptr[T any](v T) *T { return &v }

// A compaction after a tool call summarizes the user message away; the turn still reports it was sent.
func TestSentAfterMidTurnCompaction(t *testing.T) {
	big := toolUses("t1")
	big.Usage.Input = 800_000
	p := &fakeProvider{resps: []model.Response{big, text("S"), text("ok")}}
	a, _ := newAgent(t, p, fakeTool{name: "read", out: "x"})
	a.Cfg.Window = 1_000_000
	res, err := a.Turn(context.Background(), "q1")
	if err != nil || !res.Sent || textOf(a.History[0]) == "q1" {
		t.Fatalf("res %+v err %v", res, err)
	}
}
