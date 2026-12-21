package agent

import (
	"clicoder/internal/harness"
	"clicoder/internal/hook"
	"clicoder/internal/model"
	"clicoder/internal/session"
	"encoding/json"
	"sync"
)

// Config controls model choice and the shell approval policy.
type Config struct {
	Model    string
	Effort   string
	Allow    []string
	Deny     []string
	Yes      bool
	Mode     model.PermMode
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
	// ParentID is the parent session of a subagent, "" for the main agent.
	ParentID string
	// Snapshot is the file an edit or write call is about to change, logged before it runs for /undo; nil: none.
	Snapshot func(name string, input json.RawMessage) (model.FileBefore, bool)

	perm       grants  // this agent's own; a subagent uses its parent's through shared
	shared     *grants // nil: perm
	lastPrefix string
	retryAt    int // after a failed compaction, retry only once Used reaches this
	spent      int // output tokens of this turn before a mid-turn compaction
	subUsage   model.Usage
	subCost    float64 // this turn's subagent cost, priced at each child's model
	turnOut    int     // output tokens of this turn so far, for a subagent's task budget
	subWarn    string  // a subagent warning for this turn's band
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
	// SubCost is what this turn's subagents cost; their tokens are not in Usage.
	SubCost  float64
	SubUsage model.Usage // this turn's subagent tokens
	Sent     bool        // the user message was logged: the model sees it, even once a compaction summed it up
}

// Task is the task tool: it runs a subagent with a harness profile and returns only the
// subagent's final reply. Parent is set once the parent agent is built.
type Task struct {
	Parent  *Agent
	Harness harness.Harness
	// Open creates a child session log, logs st in it and returns the writer and its id.
	Open func(st session.Start) (*session.Writer, string, error)
	Sink Sink // shows the child's tool calls; nil uses the parent's sink
	// Skill is the skill tool built from Harness, so a child's skills match its index.
	// Nil uses the parent's skill tool.
	Skill Tool
}

// taskArgs is the task tool's input.
type taskArgs struct {
	Profile string `json:"profile"`
	Prompt  string `json:"prompt"`
}

// childSink hides a subagent's text and marks its tool calls.
type childSink struct {
	Sink
}

// shellArgs is the part of shell tool input the policy reads.
type shellArgs struct {
	Command string `json:"command"`
}

// grants are the "always allow" answers of a session. mu also serializes asks, so parallel calls
// never prompt at once and a call waiting for its turn sees a grant made meanwhile.
type grants struct {
	mu    sync.Mutex
	edits bool
	shell []string
}
