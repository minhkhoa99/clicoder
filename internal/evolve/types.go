// Package evolve improves the harness from session logs: reflect -> probe -> compare -> adopt.
// It runs only when the user invokes `clicoder evolve`.
package evolve

import "clicoder/internal/model"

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
	Candidates []Candidate `json:"candidates"`
}
