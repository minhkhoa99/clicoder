package main

import (
	"clicoder/internal/agent"
	"clicoder/internal/config"
	"clicoder/internal/model"
	"clicoder/internal/ui"
	"os"
)

// replState is what the read-eval loop works with.
type replState struct {
	agent *agent.Agent
	term  *ui.Prompter
	cfg   config.Config
	sig   <-chan os.Signal
	git   <-chan model.GitState // code state to log before the first turn; nil when there is none
}

// setup is what a session pins at its start: replayed from the log on resume.
type setup struct {
	Prefix     model.Prefix
	Tools      []agent.Tool
	TaskBudget int
	Hash       string
	Task       *agent.Task // the task tool when the session has it; wired once the agent exists
}
