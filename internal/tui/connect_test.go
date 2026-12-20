package tui

import (
	"clicoder/internal/model"
	"slices"
	"strings"
	"testing"
)

const orURL = "https://openrouter.ai/api/v1"

// toModelStep runs /connect up to the model step and returns the Fetch effect.
func toModelStep(t *testing.T) (State, Effect) {
	t.Helper()
	s, _ := enter(stAI(), "/connect")
	if s.Connect == nil || s.Connect.Step != 1 {
		t.Fatalf("%+v", s.Connect)
	}
	s, _ = enter(s, "OpenRouter")
	s, _ = enter(s, "https://openrouter.ai/api/v1/")
	if s.Input.Text() != "OPENROUTER_API_KEY" {
		t.Fatalf("prefill %q", s.Input.Text())
	}
	return press(s, KeyEnter, 0)
}

func TestConnectFlow(t *testing.T) {
	s, ef := toModelStep(t)
	want := Connect{Step: 4, Name: "openrouter", URL: "https://openrouter.ai/api/v1", KeyEnv: "OPENROUTER_API_KEY"}
	if ef.Fetch == nil || *ef.Fetch != want || !s.Connect.Fetching {
		t.Fatalf("%+v", ef.Fetch)
	}
	if !strings.Contains(View(s, t0).String(), "Connect a provider (4/4): model — loading list…") {
		t.Fatal(View(s, t0).String())
	}
	s = OnAgent(s, AgentEvent{Kind: AgentModels, URL: orURL, List: []string{"a/b", "c"}}, t0)
	if s.Pop.Kind != PopModels || len(s.Pop.Items) != 2 {
		t.Fatalf("%+v", s.Pop)
	}
	s, _ = typeIn(s, "c")
	s, ef = press(s, KeyEnter, 0)
	want.Model = "c"
	if ef.Save == nil || *ef.Save != want {
		t.Fatalf("%+v", ef.Save)
	}
}

func TestConnectTypedModel(t *testing.T) {
	s, _ := toModelStep(t)
	s, ef := enter(s, "my-model") // typed before the list came
	if ef.Save == nil || ef.Save.Model != "my-model" {
		t.Fatalf("%+v", ef)
	}
	if s = OnAgent(s, AgentEvent{Kind: AgentModels, URL: orURL, List: []string{"x"}}, t0); s.Pop.Kind != PopNone {
		t.Fatal("a list after the model was given is ignored")
	}
}

func TestConnectBadInputs(t *testing.T) {
	s, _ := enter(stAI(), "/connect")
	if s, _ = enter(s, "a b"); s.Connect.Step != 1 || s.Notice != "name: letters, digits, . _ - only" {
		t.Fatal(s.Connect.Step, s.Notice)
	}
	s, _ = enter(s, "x") // the bad name was kept in the input: clear it first
	s.Input = setInput(s.Input, "")
	s, _ = enter(s, "x")
	if s.Connect.Step != 2 || s.Connect.Name != "x" {
		t.Fatalf("%+v", s.Connect)
	}
	if s, _ = enter(s, "ftp://x"); s.Connect.Step != 2 || s.Notice != "base URL must start with http:// or https://" {
		t.Fatal(s.Notice)
	}
}

func TestConnectRefusesKeyAsEnvName(t *testing.T) {
	for _, v := range []string{"sk-proj-AbC", "AbCdEf123", "OR KEY"} {
		if ok, _ := validKeyEnv(v); ok {
			t.Errorf("%q accepted", v)
		}
	}
	for _, v := range []string{"OR_KEY", "", "_X9"} {
		if ok, _ := validKeyEnv(v); !ok {
			t.Errorf("%q refused", v)
		}
	}
	s, _ := enter(stAI(), "/connect")
	s, _ = enter(s, "x")
	s, _ = enter(s, "http://h")
	s.Input = setInput(s.Input, "sk-live-123")
	if s, _ = press(s, KeyEnter, 0); s.Connect.Step != 3 ||
		s.Notice != "enter the NAME of an environment variable, not the key itself" {
		t.Fatal(s.Notice)
	}
}

func TestConnectNotInHistory(t *testing.T) {
	s, _ := toModelStep(t)
	s, _ = enter(s, "m")
	if len(s.Input.Hist) != 0 {
		t.Fatal(s.Input.Hist)
	}
}

func TestConnectEscCancels(t *testing.T) {
	s, _ := enter(stAI(), "/connect")
	s, _ = enter(s, "x")
	s, _ = typeIn(s, "http")
	if s, _ = press(s, KeyEsc, 0); s.Connect != nil || s.Input.Text() != "" {
		t.Fatal(s.Connect, s.Input.Text())
	}
	if s = OnAgent(s, AgentEvent{Kind: AgentModels, List: []string{"x"}}, t0); s.Pop.Kind != PopNone {
		t.Fatal("a late list after Esc is ignored")
	}
	s, _ = enter(stAI(), "/connect")
	if s, _ = press(s, KeyRune, ModCtrl); s.Connect == nil {
		t.Fatal("ctrl+rune 0 is no Ctrl+C")
	}
	if s, _ = Update(s, Event{Key: KeyRune, Rune: 'c', Mod: ModCtrl}, t0); s.Connect != nil {
		t.Fatal("Ctrl+C closes the dialog")
	}
}

func TestConnectFetchError(t *testing.T) {
	s, _ := toModelStep(t)
	s = OnAgent(s, AgentEvent{Kind: AgentModels, URL: orURL, Text: "boom"}, t0)
	if !strings.Contains(s.Notice, "boom") || s.Connect.Fetching {
		t.Fatal(s.Notice)
	}
	if _, ef := enter(s, "m"); ef.Save == nil || ef.Save.Model != "m" {
		t.Fatalf("%+v", ef)
	}
}

func TestConnectSavedNote(t *testing.T) {
	s, _ := toModelStep(t)
	s, _ = enter(s, "c")
	ms := []model.ModelChoice{{ID: "openrouter/c", Provider: "openrouter", NoKey: "OPENROUTER_API_KEY"}}
	s = OnAgent(s, AgentEvent{Kind: AgentSaved, Models: ms}, t0)
	if s.Connect != nil || !slices.Equal(s.Models, ms) || len(s.Log) != 1 {
		t.Fatalf("%+v %+v", s.Connect, s.Log)
	}
	l := s.Log[0].Text
	if !strings.Contains(l, "Connected openrouter.") || !strings.Contains(l, keyHint("OPENROUTER_API_KEY")) {
		t.Fatal(l)
	}
	s, _ = toModelStep(t)
	s, _ = enter(s, "c")
	if s = OnAgent(s, AgentEvent{Kind: AgentSaved, Text: "disk full"}, t0); s.Log[0].Kind != EntryErr || s.Connect == nil {
		t.Fatalf("%+v", s.Log)
	}
}

func TestConnectBusy(t *testing.T) {
	s := stAI()
	s.Busy = true
	if s, _ = enter(s, "/connect"); s.Connect != nil || s.Notice != busyNotice {
		t.Fatal(s.Notice)
	}
	s, _ = toModelStep(t)
	s.Busy = true // a palette custom command started a turn
	if s, ef := enter(s, "m"); ef.Save != nil || s.Notice != busyNotice || s.Connect == nil {
		t.Fatal(ef, s.Notice)
	}
}

func TestConnectNoChatPlaceholder(t *testing.T) {
	s, _ := enter(stAI(), "/connect")
	if out := View(s, t0).String(); strings.Contains(out, "Ask anything") {
		t.Fatal(out)
	}
}

func TestConnectFetchErrorSaysWhatToDoFirst(t *testing.T) {
	s, _ := toModelStep(t)
	s = OnAgent(s, AgentEvent{Kind: AgentModels, URL: orURL, Text: strings.Repeat("x", 200)}, t0)
	if !strings.HasPrefix(s.Notice, "type the model id") {
		t.Fatal(s.Notice)
	}
}

// A refused answer stays in the input; Ctrl+Enter or Alt+Enter must not send it as a message.
func TestConnectModifiedEnterNeverSends(t *testing.T) {
	for _, m := range []Mod{ModCtrl, ModAlt, ModShift} {
		s, _ := enter(stAI(), "/connect")
		s, _ = enter(s, "x")
		s, _ = enter(s, "http://h")
		s.Input = setInput(s.Input, "sk-Secret-Key")
		s, ef := press(s, KeyEnter, m)
		if ef.Submit != "" || ef.Turn != "" || ef.Typed != "" || len(s.Input.Hist) != 0 || s.Connect == nil {
			t.Fatalf("mod %v: %+v hist %v", m, ef, s.Input.Hist)
		}
	}
}

func TestConnectStaleListIgnored(t *testing.T) {
	s, _ := toModelStep(t) // fetch for https://openrouter.ai/api/v1
	s = OnAgent(s, AgentEvent{Kind: AgentModels, URL: "http://old", List: []string{"wrong"}}, t0)
	if s.Pop.Kind != PopNone || !s.Connect.Fetching {
		t.Fatal("a list from an earlier /connect was shown")
	}
}
