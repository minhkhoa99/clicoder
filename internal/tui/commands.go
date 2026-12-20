package tui

// builtinCommands is the fixed list of built-in slash commands, in popup order.
func builtinCommands() []Item {
	return []Item{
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
}
