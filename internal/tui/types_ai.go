package tui

import (
	"clicoder/internal/model"
	"encoding/json"
)

// AgentEvent is one thing a turn reports to the UI.
type AgentEvent struct {
	Kind  AgentKind
	Text  string                // AgentText: a streamed chunk; AgentWarn: the warning; AgentToolEnd: the result
	ID    string                // AgentTool, AgentToolEnd: the call's id
	Err   bool                  // AgentToolEnd: the call failed or was refused
	Tool  string                // AgentTool, AgentAsk: the tool's name
	Input json.RawMessage       // AgentTool, AgentAsk: its input
	End   TurnEnd               // AgentEnd
	Reply chan<- model.Approval // AgentAsk: where the answer goes; buffered, so answering never blocks
	// AgentAsk of a shell command: what "always" would allow ("go test*"); "" offers no "always".
	Pattern string
	List    []string            // AgentModels: the provider's models (Text holds the error instead); AgentUndoAsk: why
	URL     string              // AgentModels: the base URL listed, to drop a late answer to an earlier /connect
	Models  []model.ModelChoice // AgentSaved: what /models offers now (Text holds the error instead)
	// AgentTool of an edit or write: the file before and after the call, when Preview (it could be read).
	Before, After string
	Preview       bool
}

// TurnEnd is how a turn or a compaction ended.
type TurnEnd struct {
	Status Status // the session's totals after it
	Note   string // a line to show: "[cancelled]", "error: …", "conversation compacted", a warning
	Err    bool   // Note is an error
	Lost   bool   // the turn's message never reached the model: /undo passes over its entry
}

// Ask is a tool call waiting for the user's answer in the permission dialog.
type Ask struct {
	Tool, Arg string // display name and main argument
	Command   string // a shell call's full command
	Pattern   string // a shell call's "always" pattern; "" offers none
	Edit      bool   // an edit or write: "always" allows every edit
	Diff      string // an edit's or write's change, from its block
	Sel       int    // the option ↑↓ is on
	Moved     bool   // ↑↓ was pressed: only then does Enter pick
	Reasoning bool   // typing a reason for a denial in the input box
	Draft     string // the input box's text, put back after the reason
	DraftCur  int
}

// Connect is the /connect dialog's answers so far. Step is the question shown: 1 name, 2 base URL, 3 key env
// var, 4 model.
type Connect struct {
	Step                     int
	Name, URL, KeyEnv, Model string
	Fetching                 bool // the model list was asked for and has not come yet
}
