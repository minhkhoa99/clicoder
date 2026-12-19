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
}

// Printer streams model text and tool calls.
type Printer struct {
	Out io.Writer
}

// Prompter reads REPL lines and approval answers from one shared reader.
type Prompter struct {
	In  *bufio.Reader
	Out io.Writer
}

// commandArgs is the shell input field shown in approval prompts.
type commandArgs struct {
	Command string `json:"command"`
}
