package hook

import (
	"clicoder/internal/model"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

// fakeExec records the command and returns a fixed result.
type fakeExec struct {
	got model.Command
	res model.CommandResult
	err error
	n   int
}

func (f *fakeExec) run(_ context.Context, c model.Command) (model.CommandResult, error) {
	f.got, f.n = c, f.n+1
	return f.res, f.err
}

func runner(f *fakeExec, warns *[]string) Runner {
	return Runner{Exec: f.run, Dir: "/root", Warn: func(s string) { *warns = append(*warns, s) }}
}

func TestRunnerExitCodes(t *testing.T) {
	tests := []struct {
		name  string
		res   model.CommandResult
		err   error
		block bool
		warn  string
	}{
		{"exit 0", model.CommandResult{Code: 0}, nil, false, ""},
		{"exit 2", model.CommandResult{Code: 2, Stderr: " no \n"}, nil, true, ""},
		{"exit 1", model.CommandResult{Code: 1, Stderr: "boom"}, nil, false, "exit 1"},
		{"start error", model.CommandResult{}, errors.New("not found"), false, "not found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var warns []string
			f := &fakeExec{res: tt.res, err: tt.err}
			h := runner(f, &warns).Handler(Spec{Event: "pre-step", Command: "h"})
			r := h(context.Background(), Payload{Event: "pre-step"})
			if r.Block != tt.block || tt.block && r.Reason != "no" {
				t.Fatalf("result %+v", r)
			}
			wantWarn := tt.warn != "" && len(warns) == 1 && strings.Contains(warns[0], tt.warn)
			if tt.warn == "" && len(warns) != 0 || tt.warn != "" && !wantWarn {
				t.Fatalf("warnings %q", warns)
			}
		})
	}
}

func TestRunnerStdinIsPayload(t *testing.T) {
	var warns []string
	f := &fakeExec{}
	h := runner(f, &warns).Handler(Spec{Event: "pre-tool", Command: "h"})
	h(context.Background(), Payload{Event: "pre-tool", Tool: "read"})
	var m map[string]any
	if err := json.Unmarshal(f.got.Stdin, &m); err != nil || m["hook_event_name"] != "pre-tool" || f.got.Dir != "/root" {
		t.Fatalf("stdin %s, dir %q, err %v", f.got.Stdin, f.got.Dir, err)
	}
	if f.got.Line != "h" || !f.got.SplitStderr {
		t.Fatalf("command %+v", f.got)
	}
}

func TestRunnerMatch(t *testing.T) {
	var warns []string
	f := &fakeExec{}
	h := runner(f, &warns).Handler(Spec{Event: "pre-tool", Match: "sh*", Command: "h"})
	h(context.Background(), Payload{Event: "pre-tool", Tool: "shell"})
	h(context.Background(), Payload{Event: "pre-tool", Tool: "read"})
	step := runner(f, &warns).Handler(Spec{Event: "pre-step", Match: "x", Command: "h"})
	step(context.Background(), Payload{Event: "pre-step"})
	if f.n != 2 {
		t.Fatalf("ran %d times, want 2", f.n)
	}
}

func TestRunnerTimeoutWarns(t *testing.T) {
	var warns []string
	f := &fakeExec{res: model.CommandResult{TimedOut: true, Code: 2}}
	r := runner(f, &warns).Handler(Spec{Event: "pre-step", Command: "h", Timeout: 1})(context.Background(), Payload{})
	if r.Block || len(warns) != 1 || f.got.Timeout != time.Second {
		t.Fatalf("result %+v, warns %q, timeout %v", r, warns, f.got.Timeout)
	}
	runner(f, &warns).Handler(Spec{Event: "pre-step", Command: "h"})(context.Background(), Payload{})
	if f.got.Timeout != 10*time.Second {
		t.Fatalf("default timeout %v", f.got.Timeout)
	}
}

func TestRunnerReasonCapped(t *testing.T) {
	var warns []string
	f := &fakeExec{res: model.CommandResult{Code: 2, Stderr: strings.Repeat("x", 1<<20)}}
	r := runner(f, &warns).Handler(Spec{Event: "pre-step", Command: "h"})(context.Background(), Payload{})
	if !r.Block || len(r.Reason) > 4096 {
		t.Fatalf("block %v, reason %d bytes", r.Block, len(r.Reason))
	}
}

func TestRegister(t *testing.T) {
	var warns []string
	var b Bus
	f := &fakeExec{res: model.CommandResult{Code: 2, Stderr: "stop"}}
	runner(f, &warns).Register(&b, []Spec{{Event: "turn-end", Command: "h"}})
	if r := b.Fire(context.Background(), TurnEnd, Payload{Event: "turn-end"}); !r.Block || r.Reason != "stop" {
		t.Fatalf("result %+v", r)
	}
}
