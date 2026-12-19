package agent

import (
	"clicoder/internal/harness"
	"clicoder/internal/model"
	"clicoder/internal/session"
	"sync"
)

// Config controls model choice and the shell approval policy.
type Config struct {
	Model    string
	Effort   string
	Allow    []string
	Deny     []string
	Yes      bool
	MaxSteps int
}

// Agent holds one session's state. History is append-only.
type Agent struct {
	Cfg      Config
	Provider Provider
	Tools    []Tool
	Approver Approver
	Sink     Sink
	Log      *session.Writer
	Harness  harness.Harness
	History  []model.Message

	askMu sync.Mutex
}

// TurnResult summarizes one user turn.
type TurnResult struct {
	Text  string
	Stop  model.StopReason
	Usage model.Usage
	Steps int
	Tools int
}

// shellArgs is the part of shell tool input the policy reads.
type shellArgs struct {
	Command string `json:"command"`
}
