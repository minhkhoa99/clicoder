package agent

import (
	"clicoder/internal/model"
	"encoding/json"
	"testing"
)

func TestDecideModes(t *testing.T) {
	edit := json.RawMessage(`{"path":"a.go","old":"x","new":"y"}`)
	base := Config{Allow: []string{"go test *"}, Deny: []string{"rm -rf *"}}
	tests := []struct {
		mode  model.PermMode
		yes   bool
		tool  string
		input json.RawMessage
		want  Decision
	}{
		{model.PermAutoEdit, false, "edit", edit, DecideRun}, // the zero value: the REPL's and probe's behavior
		{model.PermAsk, false, "edit", edit, DecideAsk},
		{model.PermAsk, false, "shell", shellInput("go test ./..."), DecideRun},
		{model.PermAsk, false, "shell", shellInput("make"), DecideAsk},
		{model.PermAsk, false, "read", json.RawMessage(`{"path":"a"}`), DecideRun},
		{model.PermPlan, false, "edit", edit, DecideReadOnly},
		{model.PermPlan, true, "edit", edit, DecideReadOnly},
		{model.PermPlan, false, "shell", shellInput("go test ./..."), DecideAsk},
		{model.PermPlan, true, "shell", shellInput("make"), DecideAsk},
		{model.PermPlan, false, "shell", shellInput("rm -rf /"), DecideDeny},
		{model.PermPlan, false, "grep", json.RawMessage(`{}`), DecideRun},
		{model.PermBypass, false, "edit", edit, DecideRun},
		{model.PermBypass, false, "shell", shellInput("make"), DecideRun},
		{model.PermBypass, false, "shell", shellInput("rm -rf /"), DecideDeny},
	}
	for _, tt := range tests {
		cfg := base
		cfg.Mode, cfg.Yes = tt.mode, tt.yes
		if got := Decide(cfg, tt.tool, tt.input); got != tt.want {
			t.Errorf("mode %v yes %v %s %s: got %v, want %v", tt.mode, tt.yes, tt.tool, tt.input, got, tt.want)
		}
	}
}

func TestAdmitPlanRefusesEdits(t *testing.T) {
	a := &Agent{Cfg: Config{Mode: model.PermPlan}}
	call := model.Block{ToolName: "edit", Input: json.RawMessage(`{"path":"a","old":"","new":"x"}`)}
	if _, why := a.admit(t.Context(), call); why != planRefusal {
		t.Fatalf("refusal %q", why)
	}
}

func TestDecideWrite(t *testing.T) {
	in := json.RawMessage(`{"path":"a","content":"b"}`)
	for _, m := range []model.PermMode{model.PermAsk, model.PermAutoEdit, model.PermPlan, model.PermBypass} {
		if got, want := Decide(Config{Mode: m}, "write", in), Decide(Config{Mode: m}, "edit", in); got != want {
			t.Errorf("%v: write %v, edit %v", m, got, want)
		}
	}
}
