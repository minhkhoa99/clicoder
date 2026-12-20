// Package evolve improves the harness from session logs: reflect -> probe -> compare -> adopt.
// It runs only when the user invokes `clicoder evolve`.
package evolve

import (
	"clicoder/internal/agent"
	"clicoder/internal/model"
	"clicoder/internal/session"
	"context"
	"io"
	"sync"
)

// TurnStats is how one turn ended, as its session/turn-end event logs it.
type TurnStats struct {
	Status string
	Usage  model.Usage
	Steps  int
	Test   model.TestStatus
}

// Metrics are the deterministic numbers reflect gets for one session.
type Metrics struct {
	ID          string
	Turns       int // user turns, not counting turn-end hook nudges
	Steps       int
	ToolErrors  int
	Corrections int // user turns after the first: the user had to ask again
	Usage       model.Usage
	Tests       []model.TestStatus // per turn that ran tests
	Errors      []string           // first tool errors, "<tool>: <text>"
}

// Candidate is one proposed harness edit: File's whole new content.
type Candidate struct {
	File    string `json:"file"`
	Content string `json:"content"`
	Reason  string `json:"reason"`
	Lesson  string `json:"lesson"`
}

// Outcome is how a candidate's probe went.
type Outcome struct {
	Candidate Candidate
	Stats     TurnStats
	Err       error
}

// ReflectInput is what reflect shows the model.
type ReflectInput struct {
	Model, Effort string
	K             int
	Metrics       []Metrics
	Task          string            // the first task of the session probes replay
	Files         map[string]string // effective harness files by layer path
}

// proposals is the JSON reflect asks the model for.
type proposals struct {
	Candidates *[]Candidate `json:"candidates"` // nil when the key is missing
}

// Options are the `clicoder evolve` settings Run needs.
type Options struct {
	Root, Home, Session string
	Last, K, Budget     int
	Yes, Global         bool
}

// ProbeSpec is one probe: run Task once, non-interactively, in the worktree at Root.
type ProbeSpec struct {
	Root     string // the isolated worktree
	MainRoot string // the user's project, for hook trust
	Task     string
	Model    string
	Effort   string
	Provider agent.Provider // capped at the probe's share of the budget
}

// Deps are what Run needs from the outside.
type Deps struct {
	Provider agent.Provider
	// Probe runs ps and returns the path of the session log it wrote.
	Probe   func(ctx context.Context, ps ProbeSpec) (string, error)
	Confirm func(question string) (bool, error)
	Out     io.Writer
}

// sessionLog is one session's events.
type sessionLog struct {
	ID     string
	Events []session.Event
}

// baseline is the replayable session probes compare against.
type baseline struct {
	Git           model.GitState
	Task          string
	Stats         TurnStats
	Model, Effort string
}

// capProvider refuses requests once its share of the budget is spent.
type capProvider struct {
	mu    sync.Mutex
	inner agent.Provider
	left  int
}

// probeRun is the state shared by one run's probes.
type probeRun struct {
	o     Options
	d     Deps
	base  baseline
	pool  int // weighted tokens left for probes
	runID string
	// lessons are the lessons.md the target layer inherits, kept when it writes its own
	lessons string
	// remove deletes a probe's worktree; tool.WorktreeRemove unless a test replaces it
	remove func(ctx context.Context, repo, dir string) error
}

// recorder keeps the request it sends and the response it gets, for the run's log.
type recorder struct {
	inner agent.Provider
	req   model.Request
	resp  model.Response
}

// reflectLog is what .clicoder/evolve/<run>/reflect.json holds.
type reflectLog struct {
	Request model.Request  `json:"request"`
	Reply   model.Response `json:"reply"`
}
