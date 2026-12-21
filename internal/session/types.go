// Package session is the append-only log of everything the model sees.
package session

import (
	"bufio"
	"clicoder/internal/model"
	"encoding/json"
	"os"
	"time"
)

// Event is one line of a session log. Exactly one payload field is set, per Kind.
type Event struct {
	Kind  EventKind        `json:"kind"`
	At    time.Time        `json:"at"`
	Start *Start           `json:"start,omitempty"`
	Msg   *model.Message   `json:"msg,omitempty"`
	Usage *model.Usage     `json:"usage,omitempty"`
	Stop  model.StopReason `json:"stop,omitempty"`
	Meta  *RequestMeta     `json:"meta,omitempty"`
	Turn  *TurnEnd         `json:"turn,omitempty"`

	Compact *Compaction `json:"compact,omitempty"`
	Link    *Link       `json:"link,omitempty"`

	Git *model.GitState `json:"git,omitempty"`

	File   *model.FileBefore `json:"file,omitempty"`
	Rewind *Rewind           `json:"rewind,omitempty"`
}

// Undo is what undoing the last turn that is still in the history takes.
type Undo struct {
	Turn  int        // the turn to rewind
	Text  string     // its user message as logged
	Files []UndoFile // the first state of each file it changed, its subagents' included, in log order
	Shell bool       // it ran shell commands, which are not undone
	Lost  bool       // a subagent's log could not be read: its changes are not known
}

// UndoFile is a file to restore, and since when it has had the content the turn left in it: the turn's end,
// or a later undo that restored it. Changed after that, someone else changed it.
type UndoFile struct {
	Before model.FileBefore
	Since  time.Time
}

// Rewind drops turn Turn (the Turn-th user event of the log, counting rewound ones) and names the files the
// undo restored.
type Rewind struct {
	Turn  int      `json:"turn"`
	Paths []string `json:"paths,omitempty"`
}

// Link names a child session the task tool started.
type Link struct {
	ID      string `json:"id"`
	Profile string `json:"profile"`
}

// Compaction records the summary request that started a fresh conversation.
// The summary itself is the event's Msg, the first message of the new history.
type Compaction struct {
	Prompt string      `json:"prompt"`
	Usage  model.Usage `json:"usage"`
}

// Start opens a session.
type Start struct {
	Model       string `json:"model"`
	Effort      string `json:"effort"`
	HarnessHash string `json:"harnessHash"`
	Cwd         string `json:"cwd"`

	Prefix     *model.Prefix `json:"prefix,omitempty"`
	TaskBudget int           `json:"taskBudget,omitempty"`

	Parent  string `json:"parent,omitempty"`  // parent session id, for a subagent
	Profile string `json:"profile,omitempty"` // profile a subagent runs with
}

// RequestMeta fingerprints the cached prefix of one request.
type RequestMeta struct {
	PrefixHash string `json:"prefixHash"`
	ToolsHash  string `json:"toolsHash"`
	Series     int    `json:"series,omitempty"` // +1 per compaction
}

// TurnEnd closes a turn with its own totals.
type TurnEnd struct {
	Status string           `json:"status"`
	Usage  model.Usage      `json:"usage"`
	Steps  int              `json:"steps"`
	Test   model.TestStatus `json:"test,omitempty"`
	Sub    *model.Usage     `json:"sub,omitempty"` // this turn's subagent tokens; not in Usage
}

// Writer appends events to one session file.
type Writer struct {
	f   *os.File
	buf *bufio.Writer
	enc *json.Encoder
}

// Summary describes one top-level session for a picker.
type Summary struct {
	ID    string
	At    time.Time
	Model string
	Task  string // the first user message; "" when the session has none yet
}
