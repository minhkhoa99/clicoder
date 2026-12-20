package evolve

import (
	"clicoder/internal/model"
	"context"
	"strings"
	"testing"
)

type fakeProvider struct {
	resps []model.Response
	reqs  []model.Request
}

func (f *fakeProvider) Stream(_ context.Context, r model.Request, _ func(string)) (model.Response, error) {
	f.reqs = append(f.reqs, r)
	resp := f.resps[0]
	f.resps = f.resps[1:]
	return resp, nil
}

func reply(text string, u model.Usage) model.Response {
	return model.Response{
		Stop: model.StopEndTurn, Usage: u,
		Message: model.Message{Role: model.RoleAssistant, Blocks: []model.Block{{Kind: model.BlockText, Text: text}}},
	}
}

const oneCandidate = `{"candidates":[{"file":"tools.md","content":"short","reason":"fewer words",` +
	`"lesson":"keep it short"}]}`

func TestParseCandidates(t *testing.T) {
	c := func(file, content, reason, lesson string) string {
		return `{"file":"` + file + `","content":"` + content + `","reason":"` + reason + `","lesson":"` + lesson + `"}`
	}
	list := func(cs ...string) string { return `{"candidates":[` + strings.Join(cs, ",") + `]}` }
	big := strings.Repeat("x", 17<<10)
	tests := []struct {
		name  string
		text  string
		k     int
		n     int
		warns int
	}{
		{"fenced in prose", "Here:\n```json\n" + oneCandidate + "\n```\nDone.", 2, 1, 0},
		{"escape", list(c("../x", "a", "r", "l")), 2, 0, 1},
		{"guardrails", list(c("guardrails.md", "a", "r", "l")), 2, 0, 1},
		{"bad skill name", list(c("skills/Bad.md", "a", "r", "l")), 2, 0, 1},
		{"good skill", list(c("skills/go-test.md", "a", "r", "l")), 2, 1, 0},
		{"too big", list(c("tools.md", big, "r", "l")), 2, 0, 1},
		{"empty content", list(c("tools.md", "", "r", "l")), 2, 0, 1},
		{"no reason", list(c("tools.md", "a", "", "l")), 2, 0, 1},
		{"two-line lesson", list(c("tools.md", "a", "r", `l\nm`)), 2, 0, 1},
		{"long lesson", list(c("tools.md", "a", "r", strings.Repeat("l", 201))), 2, 0, 1},
		{
			"k caps", list(c("tools.md", "a", "r", "l"), c("system.md", "b", "r", "l"), c("skills/s.md", "c", "r", "l")),
			2, 2, 0,
		},
		{"prose", "I would not change anything.", 2, 0, 1},
		{"empty list", `{"candidates":[]}`, 2, 0, 0},
	}
	for _, tt := range tests {
		cs, warns := parseCandidates(tt.text, tt.k)
		if len(cs) != tt.n || len(warns) != tt.warns {
			t.Errorf("%s: %d candidates %v, warnings %q", tt.name, len(cs), cs, warns)
		}
	}
}

func TestReflectRequest(t *testing.T) {
	u := model.Usage{Input: 900, Output: 100}
	p := &fakeProvider{resps: []model.Response{reply(oneCandidate, u)}}
	in := ReflectInput{
		Model: "m", Effort: "high", K: 2, Task: "fix the bug",
		Metrics: []Metrics{{ID: "s1", Turns: 2, Errors: []string{"shell: boom"}}},
		Files:   map[string]string{"tools.md": "long tools", "system.md": "sys"},
	}
	cs, warns, got, err := Reflect(context.Background(), p, in)
	if err != nil || len(cs) != 1 || len(warns) != 0 || got != u {
		t.Fatalf("candidates %v, warns %q, usage %+v, err %v", cs, warns, got, err)
	}
	r := p.reqs[0]
	if len(r.Tools) != 0 || r.StaticCount != 1 || !strings.Contains(r.System[0], "at most 2 edits") || r.Model != "m" {
		t.Fatalf("request %+v", r)
	}
	user := r.Messages[0].Blocks[0].Text
	for _, want := range []string{"First task:", "fix the bug", `<file name="tools.md">`, "shell: boom", "s1"} {
		if !strings.Contains(user, want) {
			t.Errorf("user text lacks %q:\n%s", want, user)
		}
	}
	if strings.Index(user, `name="system.md"`) > strings.Index(user, `name="tools.md"`) {
		t.Error("files must be sorted by name")
	}
}
