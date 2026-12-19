// Package tool implements the agent's tools. Each tool is confined to Root.
package tool

import "regexp"

// Read reads a file by line range.
type Read struct{ Root string }

// Grep searches files with a regular expression.
type Grep struct{ Root string }

// Edit replaces one exact occurrence of text, or creates a file.
type Edit struct{ Root string }

// Set is every tool bound to one project root.
type Set struct {
	Read Read
	Grep Grep
	Edit Edit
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

type editArgs struct {
	Path string  `json:"path"`
	Old  *string `json:"old"`
	New  *string `json:"new"`
}
