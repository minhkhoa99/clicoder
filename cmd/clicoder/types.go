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
}

// setup is what a session pins at its start: replayed from the log on resume.
type setup struct {
	Prefix     model.Prefix
	Tools      []agent.Tool
	TaskBudget int
	Hash       string
}
