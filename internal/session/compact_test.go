package session

import (
	"clicoder/internal/model"
	"reflect"
	"testing"
)

func compactEv(summary string) Event {
	m := userEv(summary).Msg
	return Event{Kind: KindCompaction, At: at, Msg: m, Compact: &Compaction{Prompt: "p"}}
}

func systemEv(text string) Event {
	return Event{Kind: KindSystem, At: at, Msg: &model.Message{
		Role: model.RoleSystem, Blocks: []model.Block{{Kind: model.BlockText, Text: text}},
	}}
}

func usageEv(kind EventKind, u model.Usage) Event {
	return Event{Kind: kind, At: at, Usage: &u, Msg: &model.Message{Role: model.RoleAssistant}}
}

func TestDeriveCompactionResets(t *testing.T) {
	text := model.Block{Kind: model.BlockText, Text: "a"}
	got := Derive([]Event{userEv("q"), assistantEv(text), compactEv("summary"), userEv("next")})
	if want := []model.Role{model.RoleUser, model.RoleUser}; !reflect.DeepEqual(roles(got), want) {
		t.Fatalf("roles = %v, want %v", roles(got), want)
	}
	if got[0].Blocks[0].Text != "summary" {
		t.Fatalf("first = %q", got[0].Blocks[0].Text)
	}
}

func TestDeriveCrashAfterCompaction(t *testing.T) {
	text := model.Block{Kind: model.BlockText, Text: "a"}
	got := Derive([]Event{userEv("q"), assistantEv(text), compactEv("summary")})
	if len(got) != 1 || got[0].Blocks[0].Text != "summary" {
		t.Fatalf("got %+v", got)
	}
}

func TestDeriveKeepsSystem(t *testing.T) {
	text := model.Block{Kind: model.BlockText, Text: "a"}
	got := Derive([]Event{userEv("q"), systemEv("env"), assistantEv(text)})
	want := []model.Role{model.RoleUser, model.RoleSystem, model.RoleAssistant}
	if !reflect.DeepEqual(roles(got), want) {
		t.Fatalf("roles = %v, want %v", roles(got), want)
	}
}

func TestLoggedCountMatchesDerive(t *testing.T) {
	text := model.Block{Kind: model.BlockText, Text: "a"}
	logs := [][]Event{
		{userEv("q"), assistantEv(text), compactEv("s"), userEv("next")},
		{userEv("q"), assistantEv(text), compactEv("s")},
		{userEv("q"), systemEv("env"), assistantEv(text)},
	}
	for i, evs := range logs {
		if n, d := LoggedCount(evs), len(Derive(evs)); n != d {
			t.Errorf("log %d: LoggedCount %d, len(Derive) %d", i, n, d)
		}
	}
	open := []Event{userEv("q"), assistantEv(toolUse("t1"))}
	if n, d := LoggedCount(open), len(Derive(open)); n != d-1 {
		t.Errorf("unanswered tool_use: LoggedCount %d, len(Derive) %d", n, d)
	}
}

func TestLastInput(t *testing.T) {
	evs := []Event{usageEv(KindAssistant, model.Usage{Input: 10, CacheRead: 90}), compactEv("s")}
	if got := LastInput(evs); got != 0 {
		t.Fatalf("after compaction = %d, want 0", got)
	}
	evs = append(evs, usageEv(KindDiscarded, model.Usage{Input: 5, CacheRead: 7, Output: 100}))
	if got := LastInput(evs); got != 12 {
		t.Fatalf("LastInput = %d, want 12", got)
	}
}

func TestLastStart(t *testing.T) {
	evs := []Event{{Kind: KindStart, Start: &Start{Model: "a"}}, userEv("q"), {Kind: KindStart, Start: &Start{Model: "b"}}}
	if s := LastStart(evs); s == nil || s.Model != "b" {
		t.Fatalf("LastStart = %+v", s)
	}
	if LastStart(nil) != nil {
		t.Fatal("LastStart(nil) != nil")
	}
}

// A crash between the env message and the reply must not leave a system message before
// the next user message.
func TestDeriveClosesTrailingSystem(t *testing.T) {
	evs := []Event{userEv("q"), systemEv("env")}
	got := Derive(evs)
	if len(got) != 3 || got[2].Role != model.RoleAssistant {
		t.Fatalf("roles = %v", roles(got))
	}
	if LoggedCount(evs) != 2 {
		t.Fatalf("LoggedCount = %d", LoggedCount(evs))
	}
}
