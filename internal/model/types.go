// Package model holds data shared by every clicoder package. It imports no internal package.
package model

import (
	"encoding/json"
	"time"
)

// Block is one piece of message content.
// Raw is the provider's exact JSON for assistant blocks; it is re-sent unchanged.
type Block struct {
	Kind     BlockKind       `json:"kind"`
	Text     string          `json:"text,omitempty"`
	ToolID   string          `json:"toolId,omitempty"`
	ToolName string          `json:"toolName,omitempty"`
	Input    json.RawMessage `json:"input,omitempty"`
	IsError  bool            `json:"isError,omitempty"`
	Raw      json.RawMessage `json:"raw,omitempty"`
}

// Message is one turn of the conversation.
type Message struct {
	Role   Role    `json:"role"`
	Blocks []Block `json:"blocks"`
}

// ToolSpec describes a tool to the model.
type ToolSpec struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Schema      json.RawMessage `json:"schema"`
}

// Prefix is a session's fixed request prefix: system sections, the cache split after
// StaticCount sections, and tool specs. Logged at session start and replayed on resume.
type Prefix struct {
	System      []string   `json:"system"`
	StaticCount int        `json:"staticCount"`
	Tools       []ToolSpec `json:"tools"`
	// Skills are the bodies the skill tool serves, pinned with the index System lists.
	Skills map[string]string `json:"skills,omitempty"`
}

// Request is one model call. The first StaticCount System sections never change within a session.
type Request struct {
	Model       string     `json:"model"`
	Effort      string     `json:"effort"`
	System      []string   `json:"system"`
	StaticCount int        `json:"staticCount"`
	Tools       []ToolSpec `json:"tools"`
	Messages    []Message  `json:"messages"`
	MaxTokens   int        `json:"maxTokens"`
	TaskBudget  int        `json:"taskBudget,omitempty"`
	// TaskRemaining carries the budget left into a conversation restarted by compaction; 0 = total.
	TaskRemaining int `json:"taskRemaining,omitempty"`
}

// Usage counts tokens of one or more requests.
type Usage struct {
	Input      int `json:"input"`
	Output     int `json:"output"`
	CacheRead  int `json:"cacheRead"`
	CacheWrite int `json:"cacheWrite"`
}

// Approval is the user's answer to a tool call: Always also allows its kind for the rest of the session
// (every edit, or the command's first two words); a denial may carry a Reason for the model.
type Approval struct {
	Allow  bool
	Always bool
	Reason string
}

// ModelChoice is a model the UI can offer. NoKey names the env var its key should be in when that is
// empty; "" means it can be used.
type ModelChoice struct {
	ID, Provider, NoKey string
}

// Response is the result of one model call.
type Response struct {
	Message         Message    `json:"message"`
	Stop            StopReason `json:"stop"`
	Usage           Usage      `json:"usage"`
	RefusalCategory string     `json:"refusalCategory,omitempty"`
}

// Command is one shell command line to run, for the shell tool and for external hooks.
type Command struct {
	Dir         string
	Line        string
	Stdin       []byte
	Timeout     time.Duration
	SplitStderr bool // false: stderr goes into Output with stdout
}

// GitState is the code a session ran on: HEAD plus the uncommitted diff of tracked files,
// so `clicoder evolve` can replay the session's task on the same code.
type GitState struct {
	Head     string `json:"head"`
	Patch    []byte `json:"patch,omitempty"`
	TooLarge bool   `json:"tooLarge,omitempty"` // the diff was over the cap and is not kept
}

// CommandResult is how a Command ended.
type CommandResult struct {
	Code     int
	Output   string
	Stderr   string
	TimedOut bool
}

// FileBefore is a file's content before an edit or write changed it, so /undo can put it back.
type FileBefore struct {
	Path    string `json:"path"` // absolute
	Content []byte `json:"content,omitempty"`
	Existed bool   `json:"existed,omitempty"`
	Skipped bool   `json:"skipped,omitempty"` // over 1 MiB or unreadable: not kept, cannot be restored
	Dir     string `json:"dir,omitempty"`     // !Existed: the topmost folder the change creates, "" when none
	Shell   bool   `json:"shell,omitempty"`   // a shell command ran instead: nothing kept, no Path
}
