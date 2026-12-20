// Package ui writes to the terminal: streamed text, tool lines, approval prompts, the band.
package ui

import (
	"bufio"
	"clicoder/internal/model"
	"io"
)

// BandData is what the after-turn band shows.
type BandData struct {
	Cost       float64
	CacheRatio float64 // 0..1, from budget.CacheRatio; ui may not import budget
	Usage      model.Usage
	Tools      int
	Harness    string
	Warn       string // shown last, after ⚠, when set
	Test       model.TestStatus
}

// Printer streams model text and tool calls.
type Printer struct {
	Out io.Writer
}

// Prompter reads REPL lines and approval answers from one shared reader.
// A read abandoned on cancel stays pending; the next reader gets its line.
type Prompter struct {
	In  *bufio.Reader
	Out io.Writer

	pending chan lineResult
}

// lineResult is one line (or error) from the background read.
type lineResult struct {
	line string
	err  error
}

// commandArgs is the shell input field shown in approval prompts.
type commandArgs struct {
	Command string `json:"command"`
}
