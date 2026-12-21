package main

import (
	"clicoder/internal/agent"
	"clicoder/internal/config"
	"clicoder/internal/llm"
	"clicoder/internal/model"
	"clicoder/internal/session"
	"clicoder/internal/tui"
	"clicoder/internal/ui"
	"io"
	"net/http"
	"os"
	"sync"
)

// wiring is where an agent's warnings, approvals and progress go: the terminal for the REPL, the
// full-screen UI for the TUI.
type wiring struct {
	Out      io.Writer
	Approver agent.Approver
	Sink     agent.Sink
}

// tuiBackend runs the full-screen UI's turns on an agent, one session at a time. The session starts
// with the first turn, so opening and closing clicoder leaves no file.
type tuiBackend struct {
	mu       sync.Mutex // held by a running Turn or Compact: close waits for it
	cfg      config.Config
	p        agent.Provider
	a        *agent.Agent // nil until the session's first turn
	w        *session.Writer
	emit     func(tui.AgentEvent) // the running call's
	last     model.PermMode       // the mode of the last turn sent
	turns    int
	total    model.Usage // the session's tokens, subagents included
	cost     float64
	closeErr error      // from closing an earlier session's log
	ran      []string   // "!" commands and their output, sent with the next turn's message
	sent     []sentTurn // each logged turn still in the history, oldest first, for /undo
	shells   int        // "!" commands run: their block ids
	// extra is the router's map of config.json providers: a provider /connect saves is routed at once.
	extra map[string]llm.Endpoint
	http  *http.Client // the router's, for listing a provider's models
}

// replState is what the read-eval loop works with.
type replState struct {
	agent *agent.Agent
	term  *ui.Prompter
	cfg   config.Config
	sig   <-chan os.Signal
	// needGit: log the code state before the first turn (new sessions only)
	needGit bool
}

// setup is what a session pins at its start: replayed from the log on resume.
type setup struct {
	Prefix     model.Prefix
	Tools      []agent.Tool
	TaskBudget int
	Hash       string
	Task       *agent.Task // the task tool when the session has it; wired once the agent exists
}

// noAsk denies every prompt: a probe runs unattended, so only commands the policy allows run.
type noAsk struct{}

// probeSink shows a probe's tool calls, one line each.
type probeSink struct{ Out io.Writer }

// subCmd is `clicoder resume|fork [id]`; ID "" means pick from a list.
type subCmd struct {
	Name string
	ID   string
}

// sentTurn is a turn as the user typed it, and the mode it ran in.
type sentTurn struct {
	text string
	mode model.PermMode
	ran  []string // the "!" output it carried
}
