// Package tool implements the agent's tools. Each tool is confined to Root.
package tool

import (
	"regexp"
	"time"
)

// Read reads a file by line range.
type Read struct{ Root string }

// Grep searches files with a regular expression.
type Grep struct{ Root string }

// Edit replaces one exact occurrence of text, or creates a file.
type Edit struct{ Root string }

// Write writes a whole file.
type Write struct{ Root string }

// Glob lists files whose paths match a glob.
type Glob struct{ Root string }

// Shell runs one command in Root with a timeout (0 = 120s).
type Shell struct {
	Root    string
	Timeout time.Duration
}

// Skill returns a harness skill's instructions by name.
type Skill struct {
	Skills map[string]string
}

// skillArgs is the skill tool's input.
type skillArgs struct {
	Name string `json:"name"`
}

// Set is every tool bound to one project root.
type Set struct {
	Read  Read
	Grep  Grep
	Edit  Edit
	Shell Shell
	Write Write
	Glob  Glob
}

type readArgs struct {
	Path   string `json:"path"`
	Offset int    `json:"offset"`
	Limit  int    `json:"limit"`
}

type grepArgs struct {
	Pattern string `json:"pattern"`
	Path    string `json:"path"`
	Glob    string `json:"glob"`
}

// grepScan accumulates matches during one directory walk.
type grepScan struct {
	root string
	re   *regexp.Regexp
	glob string
	out  []string
}

type shellArgs struct {
	Command string `json:"command"`
}

type writeArgs struct {
	Path    string  `json:"path"`
	Content *string `json:"content"`
}

type globArgs struct {
	Pattern string `json:"pattern"`
	Path    string `json:"path"`
}

type editArgs struct {
	Path string  `json:"path"`
	Old  *string `json:"old"`
	New  *string `json:"new"`
}

// capBuffer keeps the first and last max bytes of a stream and counts what it drops,
// so a chatty command cannot exhaust memory before output is truncated.
type capBuffer struct {
	max     int
	head    []byte
	tail    []byte
	dropped int
}

// attached is what one "@" word attaches: path as written (trimmed), abs to spot a second spelling, the
// block's text, and whether it is a directory. path "" when there is nothing to attach.
type attached struct {
	path, abs, body string
	dir             bool
}
