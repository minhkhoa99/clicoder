package ui

import (
	"encoding/json"
	"fmt"
)

const (
	dim   = "\x1b[2m"
	reset = "\x1b[0m"
	maxIn = 80
)

// OnText prints a streamed text chunk as it arrives.
func (p Printer) OnText(s string) { fmt.Fprint(p.Out, s) }

// OnTool prints one dimmed line per tool call, input cut to 80 chars.
func (p Printer) OnTool(_, name string, input json.RawMessage) {
	in := []rune(string(input))
	if len(in) > maxIn {
		in = append(in[:maxIn], '…')
	}
	fmt.Fprintf(p.Out, "\n%s· %s %s%s\n", dim, name, string(in), reset)
}

// OnToolEnd prints nothing: the line REPL shows only calls.
func (Printer) OnToolEnd(string, string, bool) {}
