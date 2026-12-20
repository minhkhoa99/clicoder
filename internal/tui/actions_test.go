package tui

import (
	"testing"
)

func withCustom(s State, cmds ...Item) State {
	s.Commands, _ = mergeCommands(builtinCommands(), cmds)
	return s
}

// enter types text and presses Enter.
func enter(s State, text string) (State, Effect) {
	s, _ = typeIn(s, text)
	return press(s, KeyEnter, 0)
}

func TestCommandHelp(t *testing.T) {
	if s, _ := enter(st(), "/help"); !s.Help || s.Input.Text() != "" {
		t.Fatal(s.Help, s.Input.Text())
	}
}

func TestCommandAgents(t *testing.T) {
	s, _ := enter(st(), "/agents")
	if s.Pop.Kind != PopAgents || len(s.Pop.Items) != 2 || s.Pop.Sel != 0 {
		t.Fatalf("%+v", s.Pop)
	}
	s, _ = press(s, KeyDown, 0)
	if s, _ = press(s, KeyEnter, 0); s.Agent != "Plan" || s.Pop.Kind != PopNone {
		t.Fatal(s.Agent, s.Pop.Kind)
	}
	if s, _ = enter(s, "/agents"); s.Pop.Sel != 1 {
		t.Fatal("the current agent is selected", s.Pop.Sel)
	}
}

func TestCommandClear(t *testing.T) {
	s := st()
	s.Msgs = []string{"a"}
	s.Status.Tokens = 5
	if s, _ = enter(s, "/clear"); s.Msgs != nil || s.Input.Text() != "" || s.Status.Tokens != 5 {
		t.Fatal(s.Msgs, s.Input.Text())
	}
	s.Msgs = []string{"a"}
	if s, _ = enter(s, "/new"); s.Msgs != nil || s.Status.Tokens != 0 {
		t.Fatal(s.Msgs, s.Status)
	}
}

func TestCommandExit(t *testing.T) {
	if _, ef := enter(st(), "/exit"); !ef.Quit {
		t.Fatal(ef)
	}
}

func TestCommandEditorEffect(t *testing.T) {
	s, _ := typeIn(st(), "draft")
	s, _ = Update(s, Event{Key: KeyRune, Rune: 'p', Mod: ModCtrl}, t0)
	s, ef := enter(s, "editor")
	if !ef.Editor || s.Input.Text() != "draft" {
		t.Fatal(ef, s.Input.Text())
	}
}

func TestCommandNotYet(t *testing.T) {
	s, ef := enter(st(), "/models")
	if s.Notice != "/models is not available yet (phase 3)" || ef != (Effect{}) {
		t.Fatal(s.Notice, ef)
	}
	if s, _ = enter(s, "/undo"); s.Notice != "/undo is not available yet (phase 4)" {
		t.Fatal(s.Notice)
	}
}

func TestUnknownCommand(t *testing.T) {
	s, ef := enter(st(), "/zz top")
	if s.Notice != "unknown command /zz" || s.Input.Text() != "/zz top" || ef.Submit != "" {
		t.Fatal(s.Notice, s.Input.Text(), ef)
	}
}

func TestSlashArgs(t *testing.T) {
	s := withCustom(st(), Item{Name: "review", Prompt: "Review $ARGUMENTS.", Kind: ItemCustom})
	s, ef := enter(s, "/review parser")
	if ef.Submit != "Review parser." || ef.Typed != "/review parser" || s.Input.Text() != "" {
		t.Fatalf("%+v %q", ef, s.Input.Text())
	}
	if s.Msgs[len(s.Msgs)-1] != "Review parser." || s.Input.Hist[len(s.Input.Hist)-1] != "/review parser" {
		t.Fatal(s.Msgs, s.Input.Hist)
	}
	if s, ef = enter(s, "/help me"); !s.Help || ef.Submit != "" {
		t.Fatal("a built-in takes args too, and ignores them", ef)
	}
}

func TestCustomNeedsArgs(t *testing.T) {
	s := withCustom(st(), Item{Name: "review", Prompt: "Review $ARGUMENTS.", Kind: ItemCustom})
	s, ef := enter(s, "/review")
	if ef.Submit != "" || s.Input.Text() != "/review " || s.Pop.Kind != PopNone {
		t.Fatalf("%+v %q", ef, s.Input.Text())
	}
	if _, ef = press(s, KeyEnter, 0); ef.Submit != "Review ." {
		t.Fatal("typed with no args still runs", ef)
	}
}

func TestCustomNoArgsRuns(t *testing.T) {
	s := withCustom(st(), Item{Name: "deploy", Prompt: "Deploy it.", Kind: ItemCustom})
	s, ef := enter(s, "/deploy")
	if ef.Submit != "Deploy it." || ef.Typed != "/deploy" || s.Input.Text() != "" {
		t.Fatalf("%+v", ef)
	}
	s = withCustom(st(), Item{Name: "blank", Kind: ItemCustom})
	if s, ef = enter(s, "/blank"); ef.Submit != "" || s.Notice != "/blank has an empty prompt" {
		t.Fatal(ef, s.Notice)
	}
}
