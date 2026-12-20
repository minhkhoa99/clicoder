package agent

//go:generate stringer -type=Decision

// Decision is what the approval policy says about one tool call.
type Decision uint8

const (
	DecideRun Decision = iota
	DecideAsk
	DecideDeny
	DecideReadOnly // an edit in plan mode
)
