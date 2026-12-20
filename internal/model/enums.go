package model

//go:generate stringer -type=Role,BlockKind,StopReason,TestStatus,PermMode

// Values are persisted in session logs: append new ones at the end, never reorder.

// Role is who authored a message.
type Role uint8

const (
	RoleUser Role = iota
	RoleAssistant
	RoleSystem // mid-conversation operator message (env facts)
)

// BlockKind is the kind of a content block.
type BlockKind uint8

const (
	BlockText BlockKind = iota
	BlockThinking
	BlockToolUse
	BlockToolResult
)

// StopReason is why the model stopped generating.
type StopReason uint8

const (
	StopEndTurn StopReason = iota
	StopToolUse
	StopMaxTokens
	StopRefusal
	StopOther
)

// TestStatus is the outcome of the last test command a turn ran.
type TestStatus uint8

const (
	TestNone TestStatus = iota
	TestPass
	TestFail
)

// PermMode is which tool calls run without asking the user. Not persisted.
type PermMode uint8

const (
	PermAutoEdit PermMode = iota // edits run, shell asks unless allowed: the zero value, the line REPL's mode
	PermAsk                      // edits and shell ask
	PermPlan                     // read-only: edits are refused, shell always asks
	PermBypass                   // everything runs; the deny list still blocks
)
