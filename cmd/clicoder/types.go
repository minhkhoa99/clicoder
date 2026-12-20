package main

import (
	"clicoder/internal/agent"
	"clicoder/internal/config"
	"clicoder/internal/model"
	"clicoder/internal/ui"
	"io"
	"os"
)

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
