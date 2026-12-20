package tui

import (
	"slices"
	"testing"
)

func TestBuiltinCommands(t *testing.T) {
	want := []Item{
		{Name: "help", Desc: "Show shortcuts and commands"},
		{Name: "agents", Desc: "Switch agent (Build / Plan)"},
		{Name: "models", Desc: "Choose a model", Phase: 3},
		{Name: "connect", Desc: "Add a provider API key", Phase: 3},
		{Name: "new", Desc: "Start a new session"},
		{Name: "sessions", Desc: "Open a previous session", Phase: 5},
		{Name: "compact", Desc: "Summarize the conversation now", Phase: 3},
		{Name: "clear", Desc: "Clear the screen (keeps the conversation)"},
		{Name: "editor", Desc: "Edit the input in $EDITOR"},
		{Name: "init", Desc: "Write AGENTS.md for this project", Phase: 3},
		{Name: "undo", Desc: "Undo the last turn", Phase: 4},
		{Name: "exit", Desc: "Quit clicoder"},
	}
	for i := range want {
		want[i].Kind = ItemBuiltin
	}
	if got := builtinCommands(); !slices.Equal(got, want) {
		t.Fatalf("%+v", got)
	}
}
