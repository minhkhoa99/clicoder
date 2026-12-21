package tui

import (
	"strings"
	"testing"
)

// OpenAI-compatible servers without ids number calls per response: a task and its child's call can share one.
func TestToolEndSkipsDoneBlock(t *testing.T) {
	s := OnAgent(stBusy(), toolEv("call_0", "task", `{"prompt":"p"}`), t0)
	s = OnAgent(s, toolEv("call_0", "task › read", `{"path":"a"}`), t0)
	s = OnAgent(s, endEv("call_0", "child", false), t0)
	s = OnAgent(s, endEv("call_0", "parent", false), t0)
	n := len(s.Log)
	if !s.Log[n-2].Done || s.Log[n-2].Out != "parent" || s.Log[n-1].Out != "child" {
		t.Fatalf("%+v", s.Log[n-2:])
	}
}

func TestFrameBlanksC1(t *testing.T) {
	f := NewFrame(10, 1)
	f.Text(0, 0, "a\u009bb", Style{})
	if got := f.String(); strings.ContainsRune(got, '\u009b') {
		t.Fatalf("%q", got)
	}
}

func TestAskQuotesInvisible(t *testing.T) {
	s := OnAgent(stBusy(), shellAsk("echo \u202eabc", ""), t0)
	if out := View(s, t0).String(); !strings.Contains(out, `\u202e`) {
		t.Fatal(out)
	}
}

func TestAskSaysNoPreview(t *testing.T) {
	s := OnAgent(stBusy(), toolEv("w1", "write", `{"path":"big.bin","content":"x"}`), t0)
	s = OnAgent(s, AgentEvent{Kind: AgentAsk, Tool: "write", Input: []byte(`{"path":"big.bin","content":"x"}`)}, t0)
	if rowOf(View(s, t0), "no preview") < 0 {
		t.Fatal(View(s, t0).String())
	}
}
