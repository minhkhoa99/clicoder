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
}

// RequestMeta fingerprints the cached prefix of one request.
type RequestMeta struct {
	PrefixHash string `json:"prefixHash"`
	ToolsHash  string `json:"toolsHash"`
	Series     int    `json:"series,omitempty"` // +1 per compaction
}

// TurnEnd closes a turn with its own totals.
type TurnEnd struct {
	Status string      `json:"status"`
	Usage  model.Usage `json:"usage"`
	Steps  int         `json:"steps"`
}

// Writer appends events to one session file.
type Writer struct {
	f   *os.File
	buf *bufio.Writer
	enc *json.Encoder
}
