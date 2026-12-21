// Package tui is the full-screen terminal UI: raw mode, input decoding, view state, layout and paint.
package tui

import (
	"bytes"
	"clicoder/internal/model"
	"context"
	"os"
	"time"
)

// Color is 0 for the terminal default, otherwise 1<<24 | 0xRRGGBB.
type Color uint32

// Style is how a cell is drawn.
type Style struct {
	FG, BG                       Color
	Bold, Dim, Italic, Underline bool
}

// Cell is one terminal column. Ch "" is the right half of a wide cell; " " is blank.
type Cell struct {
	Ch string
	St Style
}

// Frame is one full screen of cells. CX < 0 hides the cursor.
type Frame struct {
	W, H   int
	Cells  []Cell
	CX, CY int
}

// painter accumulates the bytes of one Paint call and the style the terminal has now.
type painter struct {
	b      bytes.Buffer
	mode   ColorMode
	pen    Style
	penSet bool
}

// Event is one input event, the same on every platform. Text is set for KeyPaste, W and H for KeyResize.
type Event struct {
	Key  Key
	Rune rune
	Mod  Mod
	Text string
	W, H int
	X, Y int // the mouse keys: the cell, 0-based from the window's top left
}

// keyRecord is a Windows KEY_EVENT_RECORD, kept portable so its decoding is tested everywhere.
type keyRecord struct {
	Down   bool
	Repeat uint16
	VK     uint16
	Char   uint16
	Ctrl   uint32
}

// Editor is the input box text. HistPos == len(Hist) means not browsing history; Draft holds
// the unsent text while browsing.
type Editor struct {
	Buf     []rune
	Cur     int
	Hist    []string
	HistPos int
	Draft   []rune
	Edits   map[int][]rune // history entries edited while browsing, by index; dropped on send
}

// line is one wrapped row of an Editor: rune offsets [Start, End) into Buf, without the "\n".
type line struct{ Start, End int }

// histEntry is one line of the history file.
type histEntry struct {
	Cwd  string `json:"cwd"`
	Text string `json:"text"`
}

// Status is what the status line shows. Ctx and Cache are 0..1.
type Status struct {
	Tokens     int
	Cost       float64
	HasCost    bool
	Ctx, Cache float64
}

// State is everything the screen shows. It holds no agent state.
type State struct {
	W, H                                 int
	Input                                Editor
	Log                                  []Entry // the transcript
	Agent, Model, Provider, Cwd, Version string
	Mode                                 model.PermMode // what the AI may do without asking
	BypassOK                             bool           // --yes: shift+tab also reaches bypass
	Status                               Status
	QuitAt                               time.Time // armed by the first Ctrl+C on empty input
	Commands                             []Item    // built-in, then custom commands
	Files                                []Item    // project files for "@"; nil until first asked for
	Pop                                  Popup
	PopOff                               bool // Esc closed the slash or "@" popup; open again on a text change
	Notice                               string
	HasAI                                bool      // a Backend runs turns; without one a message is only echoed
	Busy                                 bool      // a turn or a compaction is running
	Ask                                  *Ask      // a tool call waiting for the user's yes or no
	Confirm                              []string  // /undo's warnings, waiting for enter (undo anyway) or esc
	AskAt                                time.Time // when Ask appeared
	Follow                               bool      // the transcript shows its end, following new text
	Top                                  int       // first transcript row shown when not following
	NewBelow                             bool      // text arrived below the rows shown
	NoticeAt                             time.Time // when Notice appeared: it hides noticeFor later
	Help                                 bool
	Models                               []model.ModelChoice // what /models offers
	Recent                               []string            // models picked before, newest first
	Connect                              *Connect            // the /connect dialog, while it is open
}

// Effect is what an Update asks the run loop to do.
type Effect struct {
	Submit    string
	Typed     string // what the user typed, for the history, when it differs from Submit
	Quit      bool
	NeedFiles bool   // list the project files and pass them to withFiles
	Editor    bool   // edit the input in the external editor
	Turn      string // text for the model: start a turn
	Shell     string // a command the user typed after "!": run it
	Undo      bool   // undo the last turn; Force: the user already saw the warnings
	Force     bool
	Cancel    bool // stop the running turn
	Reply     bool // answer the pending ask with Approval
	Approval  model.Approval
	Compact   bool      // summarize the conversation now
	Reset     bool      // the next turn starts a new session
	Use       string    // switch to this model (a new session when the current one has a conversation)
	Was       [2]string // model and provider before Use, put back when the switch is refused
	StopFetch bool      // stop the model list request of a closed /connect
	Fetch     *Connect  // list the models of the provider being connected
	Save      *Connect  // save the provider being connected
}

// Entry is one item of the transcript.
type Entry struct {
	Kind      EntryKind
	Text      string         // user text, the AI's Markdown, a note
	Tool, Arg string         // EntryTool: display name and main argument
	Mode      model.PermMode // EntryUser: the mode it was sent in
	Typed     string         // EntryUser: the command as typed, when Text is its prompt
	Lost      bool           // EntryUser: never reached the model
	// EntryTool: the call's id; done (and failed) once its result came; open shows Diff (an edit's or write's
	// change, diffText rows) or Out (the result); both cut to 200 rows when they come.
	ID                 string
	Done, Failed, Open bool
	Out, Diff          string
}

// recDecoder decodes Windows key records across reads: a surrogate pair can span two reads.
type recDecoder struct {
	high uint16 // pending high surrogate, 0 when none
}

// rect is a row-anchored area: left column X, top row Y, width W.
type rect struct{ X, Y, W int }

// boxSpec is where the input box goes: its area, blank rows above and below the text, text rows shown.
type boxSpec struct {
	rect
	Pad, Rows int
}

// homeRects is where homeLayout puts each part of the welcome screen.
type homeRects struct {
	Left, W    int // the content column
	Logo       int // logo rows: 3 block letters, 1 the word, 0 none
	LogoY      int
	BoxY, BoxH int
	Pad, Gap   int // box padding; blank rows around the box
	Rows       int // input text rows shown
	NoticeY    int
}

// Options configure Run.
type Options struct {
	Model, Provider, Cwd, Version string
	Yes                           bool    // start in bypass mode, and let shift+tab reach it
	Backend                       Backend // runs turns; nil echoes messages (no AI)
	Providers                     Providers
	Home                          string // user home: history file and "~"; "" = no history
	Getenv                        func(string) string
	// Models is what /models offers; Recent the models picked before, newest first.
	Models     []model.ModelChoice
	Recent     []string
	Mouse      bool                                                   // wheel and click reports
	edit       func(ctx context.Context, text string) (string, error) // test seam for /editor
	interrupts <-chan os.Signal                                       // Ctrl+Break, kill -INT
	settle     time.Duration                                          // 0: resizeSettle
}

// loop is the run loop's own state: the console, the color mode, the last frame painted.
type loop struct {
	c         console
	mode      ColorMode
	clock     func() time.Time
	prev      *Frame
	histPath  string
	cwd       string
	edit      func(ctx context.Context, text string) (string, error)
	sig       <-chan os.Signal // interrupts; nil never fires
	settle    time.Duration    // repaint this long after the last resize
	painted   time.Time        // when the last paint was written (wall clock, for text coalescing)
	backend   Backend
	agent     chan AgentEvent       // the running turn's events
	cancel    context.CancelFunc    // stops the running turn; nil when none runs
	reply     chan<- model.Approval // the pending ask's answer
	providers Providers
	stopFetch context.CancelFunc // ends the running model list request; nil before the first
}

// readResult is one console read, or a panic from the reader goroutine.
type readResult struct {
	evs      []Event
	err      error
	panicked any
}

// Item is one popup row: a command, a file or an agent. Phase > 0 means the command arrives in that phase.
type Item struct {
	Name, Desc, Prompt string
	Kind               ItemKind
	Phase              int
}

// scoredItem is an Item with its fuzzy score while filtering.
type scoredItem struct {
	it Item
	n  int
}

// Popup is an open list: slash commands, the Ctrl+P palette, files after "@", or agents. Items are
// already filtered by Query; Top is the first row shown.
type Popup struct {
	Kind     PopKind
	Items    []Item
	Sel, Top int
	Query    string
	All      []Item // a dialog's unfiltered items, when it lists its own (/models, /connect's model step)
}
