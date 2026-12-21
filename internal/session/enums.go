package session

//go:generate stringer -type=EventKind

// EventKind is the kind of a logged event.
// Values are persisted: append new ones at the end, never reorder.
type EventKind uint8

const (
	KindStart EventKind = iota
	KindUser
	KindAssistant
	KindToolResults
	KindRequestMeta
	KindTurnEnd
	KindDiscarded // model output that is logged but never replayed (refusal, empty)
	KindSystem    // mid-conversation system message (env facts)
	KindCompaction
	KindSubagent   // link to a child session started by the task tool; never replayed
	KindGit        // the code state the session started on; never replayed
	KindFileBefore // a file's content before edit or write changed it, for /undo; never replayed
	KindRewind     // /undo dropped a turn: its messages are no longer replayed
)
