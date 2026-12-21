package agent

import (
	"clicoder/internal/model"
	"clicoder/internal/session"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"testing"
)

// fakeProvider replays scripted responses and records every request.
type fakeProvider struct {
	mu    sync.Mutex
	resps []model.Response
	reqs  []model.Request
}

func (f *fakeProvider) Stream(_ context.Context, r model.Request, onText func(string)) (model.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r.Messages = slices.Clone(r.Messages)
	f.reqs = append(f.reqs, r)
	resp := f.resps[0]
	f.resps = f.resps[1:]
	for _, b := range resp.Message.Blocks {
		if b.Kind == model.BlockText {
			onText(b.Text)
		}
	}
	return resp, nil
}

// fakeTool returns out, or blocks until ctx is done when block is set.
type fakeTool struct {
	name  string
	out   string
	block bool
	ran   chan struct{}
}

func (f fakeTool) Spec() model.ToolSpec {
	return model.ToolSpec{Name: f.name, Description: "fake", Schema: json.RawMessage(`{}`)}
}

func (f fakeTool) Run(ctx context.Context, _ json.RawMessage) (string, error) {
	if f.ran != nil {
		close(f.ran)
	}
	if f.block {
		<-ctx.Done()
		return "", ctx.Err()
	}
	return f.out, nil
}

type fakeApprover struct{ ok bool }

func (f fakeApprover) Approve(context.Context, string, json.RawMessage) (model.Approval, error) {
	return model.Approval{Allow: f.ok}, nil
}

type nopSink struct{}

func (nopSink) OnText(string)                         {}
func (nopSink) OnTool(_, _ string, _ json.RawMessage) {}
func (nopSink) OnToolEnd(string, string, bool)        {}

func text(s string) model.Response {
	return model.Response{
		Stop: model.StopEndTurn, Usage: model.Usage{Input: 10, Output: 5},
		Message: model.Message{Role: model.RoleAssistant, Blocks: []model.Block{{Kind: model.BlockText, Text: s}}},
	}
}

func toolUses(ids ...string) model.Response {
	m := model.Message{Role: model.RoleAssistant}
	for _, id := range ids {
		m.Blocks = append(m.Blocks, model.Block{
			Kind: model.BlockToolUse, ToolID: id, ToolName: "read",
			Input: json.RawMessage(`{"path":"a"}`),
		})
	}
	return model.Response{Stop: model.StopToolUse, Message: m}
}

func newAgent(t *testing.T, p *fakeProvider, tools ...Tool) (*Agent, string) {
	t.Helper()
	dir := t.TempDir()
	w, err := session.Open(dir, "s")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	return &Agent{
		Cfg:      Config{Model: "claude-opus-5-5", Effort: "medium", Allow: []string{"go test *"}},
		Provider: p, Tools: tools, Approver: fakeApprover{ok: true}, Sink: nopSink{},
		Log: w, Prefix: model.Prefix{System: []string{"sys"}, StaticCount: 1, Tools: Specs(tools)},
	}, filepath.Join(dir, "s.jsonl")
}

func kinds(t *testing.T, path string) []session.EventKind {
	t.Helper()
	evs, err := session.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]session.EventKind, 0, len(evs))
	for _, e := range evs {
		out = append(out, e.Kind)
	}
	return out
}

func TestTurnEndTurn(t *testing.T) {
	a, log := newAgent(t, &fakeProvider{resps: []model.Response{text("hello")}})
	res, err := a.Turn(context.Background(), "hi")
	if err != nil || res.Text != "hello" || res.Steps != 1 || res.Usage.Input != 10 {
		t.Fatalf("res %+v err %v", res, err)
	}
	want := []session.EventKind{session.KindUser, session.KindRequestMeta, session.KindAssistant, session.KindTurnEnd}
	if got := kinds(t, log); !reflect.DeepEqual(got, want) {
		t.Fatalf("log kinds %v, want %v", got, want)
	}
}

func TestTurnToolRoundTrip(t *testing.T) {
	p := &fakeProvider{resps: []model.Response{toolUses("t1"), text("done")}}
	a, _ := newAgent(t, p, fakeTool{name: "read", out: "file body"})
	res, err := a.Turn(context.Background(), "read a")
	if err != nil || res.Tools != 1 || res.Steps != 2 {
		t.Fatalf("res %+v err %v", res, err)
	}
	last := p.reqs[1].Messages[len(p.reqs[1].Messages)-1]
	if last.Role != model.RoleUser || len(last.Blocks) != 1 || last.Blocks[0].ToolID != "t1" ||
		last.Blocks[0].Text != "file body" || last.Blocks[0].IsError {
		t.Fatalf("tool result message %+v", last)
	}
}

func TestParallelResultsOneMessage(t *testing.T) {
	p := &fakeProvider{resps: []model.Response{toolUses("t1", "t2"), text("done")}}
	a, _ := newAgent(t, p, fakeTool{name: "read", out: "x"})
	if _, err := a.Turn(context.Background(), "q"); err != nil {
		t.Fatal(err)
	}
	last := p.reqs[1].Messages[len(p.reqs[1].Messages)-1]
	if len(last.Blocks) != 2 || last.Blocks[0].ToolID != "t1" || last.Blocks[1].ToolID != "t2" {
		t.Fatalf("results %+v", last.Blocks)
	}
}

func TestDeniedByUser(t *testing.T) {
	use := model.Response{Stop: model.StopToolUse, Message: model.Message{Role: model.RoleAssistant, Blocks: []model.Block{
		{Kind: model.BlockToolUse, ToolID: "t1", ToolName: "shell", Input: shellInput("make all")},
	}}}
	p := &fakeProvider{resps: []model.Response{use, text("ok")}}
	a, _ := newAgent(t, p, fakeTool{name: "shell", out: "should not run"})
	a.Approver = fakeApprover{ok: false}
	if _, err := a.Turn(context.Background(), "q"); err != nil {
		t.Fatal(err)
	}
	b := p.reqs[1].Messages[len(p.reqs[1].Messages)-1].Blocks[0]
	if !b.IsError || b.Text != "denied by user" {
		t.Fatalf("block %+v", b)
	}
}

func TestCancelDuringTool(t *testing.T) {
	ran := make(chan struct{})
	p := &fakeProvider{resps: []model.Response{toolUses("t1")}}
	a, log := newAgent(t, p, fakeTool{name: "read", block: true, ran: ran})
	ctx, cancel := context.WithCancel(context.Background())
	go func() { <-ran; cancel() }()
	_, err := a.Turn(ctx, "q")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	got := kinds(t, log)
	n := len(got)
	want := []session.EventKind{session.KindToolResults, session.KindAssistant, session.KindTurnEnd}
	if n < 3 || !slices.Equal(got[n-3:], want) {
		t.Fatalf("log kinds %v", got)
	}
	evs, _ := session.Read(log)
	msgs := session.Derive(evs)
	res := msgs[len(msgs)-2]
	if res.Role != model.RoleUser || !res.Blocks[0].IsError || res.Blocks[0].Text != "cancelled" {
		t.Fatalf("tool results %+v", res)
	}
	if note := msgs[len(msgs)-1]; note.Blocks[0].Text != "[no reply: cancelled by user]" {
		t.Fatalf("closing note %+v", note)
	}
}

func TestRefusal(t *testing.T) {
	r := model.Response{
		Stop: model.StopRefusal, RefusalCategory: "cyber",
		Message: model.Message{Role: model.RoleAssistant},
	}
	a, _ := newAgent(t, &fakeProvider{resps: []model.Response{r}})
	res, err := a.Turn(context.Background(), "q")
	if err != nil || res.Text != "refused: cyber" || res.Stop != model.StopRefusal {
		t.Fatalf("res %+v err %v", res, err)
	}
}

func TestMaxSteps(t *testing.T) {
	p := &fakeProvider{resps: []model.Response{toolUses("t1"), toolUses("t2")}}
	a, log := newAgent(t, p, fakeTool{name: "read", out: "x"})
	a.Cfg.MaxSteps = 2
	if _, err := a.Turn(context.Background(), "q"); !errors.Is(err, ErrMaxSteps) {
		t.Fatalf("err = %v", err)
	}
	if got := kinds(t, log); got[len(got)-1] != session.KindTurnEnd {
		t.Fatalf("log kinds %v", got)
	}
}

func TestRequestIsAppendOnly(t *testing.T) {
	p := &fakeProvider{resps: []model.Response{toolUses("t1"), toolUses("t2"), text("done")}}
	a, _ := newAgent(t, p, fakeTool{name: "read", out: "x"})
	if _, err := a.Turn(context.Background(), "q"); err != nil {
		t.Fatal(err)
	}
	for i := 1; i < len(p.reqs); i++ {
		prev, cur := p.reqs[i-1].Messages, p.reqs[i].Messages
		if len(cur) <= len(prev) || !reflect.DeepEqual(cur[:len(prev)], prev) {
			t.Fatalf("request %d is not an append-only extension of request %d", i, i-1)
		}
	}
	r := p.reqs[0]
	if r.StaticCount != len(r.System) || r.MaxTokens != 64000 || r.Effort != "medium" {
		t.Fatalf("request %+v", r)
	}
}
