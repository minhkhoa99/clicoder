package agent

import (
	"clicoder/internal/model"
	"clicoder/internal/session"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

// blockingProvider waits for cancel on its first call, then answers like fakeProvider.
type blockingProvider struct {
	fakeProvider
	calls int
}

func (b *blockingProvider) Stream(ctx context.Context, r model.Request, onText func(string)) (model.Response, error) {
	b.calls++
	if b.calls == 1 {
		<-ctx.Done()
		return model.Response{}, ctx.Err()
	}
	return b.fakeProvider.Stream(ctx, r, onText)
}

// slowTool tracks how many calls run at once.
type slowTool struct {
	name          string
	inFlight, max *atomic.Int32
}

func (s slowTool) Spec() model.ToolSpec {
	return model.ToolSpec{Name: s.name, Description: "slow", Schema: json.RawMessage(`{}`)}
}

func (s slowTool) Run(context.Context, json.RawMessage) (string, error) {
	n := s.inFlight.Add(1)
	defer s.inFlight.Add(-1)
	for m := s.max.Load(); n > m && !s.max.CompareAndSwap(m, n); m = s.max.Load() {
	}
	time.Sleep(20 * time.Millisecond)
	return "ok", nil
}

// checkValidHistory asserts what the API requires: no empty messages, and every tool_use
// is answered by a tool_result in the next message.
func checkValidHistory(t *testing.T, msgs []model.Message) {
	t.Helper()
	for i, m := range msgs {
		if len(m.Blocks) == 0 {
			t.Fatalf("message %d (%v) has no content: %+v", i, m.Role, msgs)
		}
		for _, b := range m.Blocks {
			if b.Kind != model.BlockToolUse {
				continue
			}
			if i+1 >= len(msgs) || !slices.ContainsFunc(msgs[i+1].Blocks, func(r model.Block) bool {
				return r.Kind == model.BlockToolResult && r.ToolID == b.ToolID
			}) {
				t.Fatalf("tool_use %s in message %d has no result: %+v", b.ToolID, i, msgs)
			}
		}
	}
}

func twoTurns(t *testing.T, a *Agent, p *fakeProvider) []model.Message {
	t.Helper()
	_, _ = a.Turn(context.Background(), "q1")
	if _, err := a.Turn(context.Background(), "q2"); err != nil {
		t.Fatal(err)
	}
	return p.reqs[len(p.reqs)-1].Messages
}

func TestRefusedReplyNotReplayed(t *testing.T) {
	refused := model.Response{Stop: model.StopRefusal, Message: model.Message{Role: model.RoleAssistant}}
	p := &fakeProvider{resps: []model.Response{refused, text("ok")}}
	a, _ := newAgent(t, p)
	msgs := twoTurns(t, a, p)
	checkValidHistory(t, msgs)
	if len(msgs) != 3 || msgs[1].Blocks[0].Text != "[no reply: refused]" {
		t.Fatalf("messages %+v", msgs)
	}
}

func TestEmptyReplyNotReplayed(t *testing.T) {
	empty := model.Response{Stop: model.StopEndTurn, Message: model.Message{Role: model.RoleAssistant}}
	p := &fakeProvider{resps: []model.Response{empty, text("ok")}}
	a, _ := newAgent(t, p)
	checkValidHistory(t, twoTurns(t, a, p))
}

func TestMaxTokensToolUseAnswered(t *testing.T) {
	cut := toolUses("t1")
	cut.Stop = model.StopMaxTokens
	p := &fakeProvider{resps: []model.Response{cut, text("ok")}}
	ran := make(chan struct{})
	a, _ := newAgent(t, p, fakeTool{name: "read", out: "x", ran: ran})
	msgs := twoTurns(t, a, p)
	checkValidHistory(t, msgs)
	select {
	case <-ran:
		t.Fatal("tool from a max_tokens response must not run")
	default:
	}
}

func TestCancelDuringStreamClosesTurn(t *testing.T) {
	p := &blockingProvider{fakeProvider: fakeProvider{resps: []model.Response{text("ok")}}}
	a, log := newAgent(t, &p.fakeProvider)
	a.Provider = p
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(50 * time.Millisecond); cancel() }()
	if _, err := a.Turn(ctx, "q1"); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if _, err := a.Turn(context.Background(), "q2"); err != nil {
		t.Fatal(err)
	}
	msgs := p.reqs[0].Messages
	checkValidHistory(t, msgs)
	if len(msgs) != 3 || msgs[1].Role != model.RoleAssistant || msgs[1].Blocks[0].Text != "[no reply: cancelled by user]" {
		t.Fatalf("messages %+v", msgs)
	}
	evs, _ := session.Read(log)
	if derived := session.Derive(evs); len(derived) != 4 {
		t.Fatalf("log derives %d messages, want 4", len(derived))
	}
}

func TestMutatingToolsRunOneAtATime(t *testing.T) {
	var inFlight, peak atomic.Int32
	use := toolUses("t1", "t2", "t3")
	use.Message.Blocks[1].ToolName = "edit"
	p := &fakeProvider{resps: []model.Response{use, text("done")}}
	a, _ := newAgent(t, p, slowTool{"read", &inFlight, &peak}, slowTool{"edit", &inFlight, &peak})
	if _, err := a.Turn(context.Background(), "q"); err != nil {
		t.Fatal(err)
	}
	if peak.Load() != 1 {
		t.Fatalf("peak concurrency %d with an edit in the batch, want 1", peak.Load())
	}
	res := p.reqs[1].Messages[len(p.reqs[1].Messages)-1].Blocks
	if len(res) != 3 || res[0].ToolID != "t1" || res[1].ToolID != "t2" || res[2].ToolID != "t3" {
		t.Fatalf("results %+v", res)
	}
}

// cancelApprover cancels the turn on its first prompt, like Ctrl+C at a y/N prompt.
type cancelApprover struct {
	cancel context.CancelFunc
	calls  *atomic.Int32
}

func (c cancelApprover) Approve(context.Context, string, json.RawMessage) (model.Approval, error) {
	c.calls.Add(1)
	c.cancel()
	return model.Approval{}, context.Canceled
}

func TestNoPromptAfterCancel(t *testing.T) {
	use := model.Response{Stop: model.StopToolUse, Message: model.Message{Role: model.RoleAssistant}}
	for _, id := range []string{"t1", "t2", "t3"} {
		use.Message.Blocks = append(use.Message.Blocks, model.Block{
			Kind: model.BlockToolUse, ToolID: id,
			ToolName: "shell", Input: shellInput("make " + id),
		})
	}
	p := &fakeProvider{resps: []model.Response{use}}
	a, _ := newAgent(t, p, fakeTool{name: "shell", out: "x"})
	ctx, cancel := context.WithCancel(context.Background())
	var calls atomic.Int32
	a.Approver = cancelApprover{cancel, &calls}
	if _, err := a.Turn(ctx, "q"); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("approver called %d times after cancel, want 1", calls.Load())
	}
}
