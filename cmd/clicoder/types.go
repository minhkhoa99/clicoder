package main

import (
	"clicoder/internal/agent"
	"clicoder/internal/config"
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
