package tui

// span is a run of text in one style.
type span struct {
	Text string
	St   Style
}

// mdLine is one rendered row of Markdown.
type mdLine []span

// langSpec drives the syntax highlighter for one language.
type langSpec struct {
	Keywords, Types []string
	Line            []string  // line comment starts
	Block           [2]string // block comment start and end
	Quotes          string    // runes that open a string
	Fold            bool      // keywords match in any case (SQL, PowerShell)
}

// rowKey names a finished entry rendered at one width.
type rowKey struct {
	E Entry
	W int
}

// diffOp is one line of a diff: op ' ' kept, '-' removed, '+' added, with its line numbers before and after.
type diffOp struct {
	op       byte
	old, new int
	text     string
}
