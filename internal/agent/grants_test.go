package agent

import (
	"clicoder/internal/harness"
	"clicoder/internal/model"
	"context"
	"encoding/json"
	"slices"
	"sync"
	"testing"
)

// scriptApprover answers from a script (then allow once) and records what it was asked.
type scriptApprover struct {
	mu      sync.Mutex
	answers []model.Approval
	asked   []string
}

func (s *scriptApprover) Approve(_ context.Context, name string, in json.RawMessage) (model.Approval, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var a struct{ Command, Path string }
	_ = json.Unmarshal(in, &a)
	s.asked = append(s.asked, name+" "+a.Command+a.Path)
	if len(s.answers) == 0 {
		return model.Approval{Allow: true}, nil
	}
	ans := s.answers[0]
	s.answers = s.answers[1:]
	return ans, nil
}

// uses is one assistant message calling each named tool with its input, ids c0, c1...
func uses(pairs ...any) model.Response {
	m := model.Message{Role: model.RoleAssistant}
	for i := 0; i < len(pairs); i += 2 {
		m.Blocks = append(m.Blocks, model.Block{
			Kind: model.BlockToolUse, ToolID: "c" + string(rune('0'+i/2)), ToolName: pairs[i].(string),
			Input: pairs[i+1].(json.RawMessage),
		})
	}
	return model.Response{Stop: model.StopToolUse, Message: m}
}

func editIn(path string) json.RawMessage {
	return json.RawMessage(`{"path":"` + path + `","old":"a","new":"b"}`)
}

var always = model.Approval{Allow: true, Always: true}

func runScript(t *testing.T, ap *scriptApprover, cfg func(*Config), resps ...model.Response) *fakeProvider {
	t.Helper()
	p := &fakeProvider{resps: append(resps, text("ok"))}
	a, _ := newAgent(t, p, fakeTool{name: "edit", out: "edited"}, fakeTool{name: "shell", out: "ran"})
	a.Approver, a.Cfg.Mode = ap, model.PermAsk
	if cfg != nil {
		cfg(&a.Cfg)
	}
	if _, err := a.Turn(context.Background(), "q"); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAlwaysEditsSkipsLaterAsks(t *testing.T) {
	ap := &scriptApprover{answers: []model.Approval{always}}
	runScript(t, ap, nil, uses("edit", editIn("a")), uses("edit", editIn("b")))
	if len(ap.asked) != 1 {
		t.Fatal(ap.asked)
	}
}

func TestAlwaysShellPattern(t *testing.T) {
	ap := &scriptApprover{answers: []model.Approval{always}}
	runScript(t, ap, nil, uses("shell", shellInput("npm test -- -x")), uses("shell", shellInput("npm test")),
		uses("shell", shellInput("npm publish")))
	if want := []string{"shell npm test -- -x", "shell npm publish"}; !slices.Equal(ap.asked, want) {
		t.Fatal(ap.asked)
	}
}

func TestGrantKeepsSafety(t *testing.T) {
	ap := &scriptApprover{answers: []model.Approval{always}}
	p := runScript(t, ap, func(c *Config) { c.Deny = []string{"git *push*"} },
		uses("shell", shellInput("git stash list")), uses("shell", shellInput("git stash list; rm x")),
		uses("shell", shellInput("git push")))
	if want := []string{"shell git stash list", "shell git stash list; rm x"}; !slices.Equal(ap.asked, want) {
		t.Fatal(ap.asked)
	}
	last := p.reqs[3].Messages[len(p.reqs[3].Messages)-1].Blocks[0]
	if last.Text != "denied by policy" {
		t.Fatal(last.Text)
	}
}

// Calls in one batch run one by one; an Always on the first covers the next.
func TestGrantAppliesToWaitingCall(t *testing.T) {
	ap := &scriptApprover{answers: []model.Approval{always}}
	runScript(t, ap, nil, uses("shell", shellInput("go vet ./a"), "shell", shellInput("go vet ./b")))
	if len(ap.asked) != 1 {
		t.Fatal(ap.asked)
	}
}

func TestDenyReason(t *testing.T) {
	ap := &scriptApprover{answers: []model.Approval{{Reason: "use go vet"}}}
	p := runScript(t, ap, nil, uses("edit", editIn("a")))
	b := p.reqs[1].Messages[len(p.reqs[1].Messages)-1].Blocks[0]
	if !b.IsError || b.Text != "denied by user: use go vet" {
		t.Fatalf("%+v", b)
	}
}

type endSink struct {
	nopSink
	ends []string
}

func (s *endSink) OnToolEnd(id, out string, isErr bool) {
	s.ends = append(s.ends, id+"|"+out+"|"+map[bool]string{true: "err", false: "ok"}[isErr])
}

func TestToolEnds(t *testing.T) {
	p := &fakeProvider{resps: []model.Response{uses("read", editIn("a"), "nope", editIn("b")), text("ok")}}
	a, _ := newAgent(t, p, fakeTool{name: "read", out: "x"})
	sink := &endSink{}
	a.Sink = sink
	if _, err := a.Turn(context.Background(), "q"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"c0|x|ok", "c1|unknown tool nope|err"}; !slices.Equal(sink.ends, want) {
		t.Fatal(sink.ends)
	}
}

func TestSubagentSharesGrants(t *testing.T) {
	logs := &childLogs{dir: t.TempDir()}
	h, err := harness.Load("", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h.Profiles = map[string]harness.Profile{"fix": {Tools: []string{"edit"}}}
	task := &Task{Harness: h, Open: logs.open}
	p := &fakeProvider{resps: []model.Response{
		taskCall("fix", "go"), uses("edit", editIn("a")), text("done"), uses("edit", editIn("b")), text("ok"),
	}}
	a, _ := newAgent(t, p, fakeTool{name: "edit", out: "edited"}, task)
	task.Parent = a
	ap := &scriptApprover{answers: []model.Approval{always}}
	a.Approver, a.Cfg.Mode = ap, model.PermAsk
	if _, err := a.Turn(context.Background(), "q"); err != nil {
		t.Fatal(err)
	}
	if len(ap.asked) != 1 {
		t.Fatal(ap.asked)
	}
}

func TestShellPattern(t *testing.T) {
	cases := map[string]string{"npm test -- -x": "npm test *", "ls": "ls *", "a; b": "", "  go  vet  ": "go vet *"}
	for in, want := range cases {
		if got := ShellPattern(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
