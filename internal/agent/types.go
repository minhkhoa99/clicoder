package agent

import (
	"clicoder/internal/hook"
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

	TaskBudget int // 0 = off
	Window     int // context window in tokens; 0 = never compact

	Test []string // shell command patterns whose exit code is a test result
}

// Agent holds one session's state. History is append-only.
type Agent struct {
	Cfg      Config
	Provider Provider
	Tools    []Tool
	Approver Approver
	Sink     Sink
	Log      *session.Writer
	History  []model.Message

	// Prefix is the session's pinned request prefix; HarnessHash names the harness it came from.
	Prefix      model.Prefix
	HarnessHash string
	// Env returns the <env> block; it is sent when it differs from the last one sent. Nil: none.
	Env func() string
	// Used is the input size of the last request: it decides compaction.
	Used int
	// Series counts compactions in this session (restored from the log on resume).
	Series int
	// Hooks fires the five hook events; nil fires none. SessionID and Cwd go in payloads.
	Hooks     *hook.Bus
	SessionID string
	Cwd       string

	askMu      sync.Mutex
	lastPrefix string
	retryAt    int // after a failed compaction, retry only once Used reaches this
	spent      int // output tokens of this turn before a mid-turn compaction
	lastTest   model.TestStatus
	endFired   bool // turn-end already fired for this turn's ending
}

// TurnResult summarizes one user turn.
type TurnResult struct {
	Text  string
	Stop  model.StopReason
	Usage model.Usage
	Steps int
	Tools int
	Warn  string // shown in the band: cache prefix changed, compaction failed
	Test  model.TestStatus
}

// shellArgs is the part of shell tool input the policy reads.
type shellArgs struct {
	Command string `json:"command"`
}
