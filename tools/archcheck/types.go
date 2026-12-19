package main

// Violation is one broken project rule.
type Violation struct {
	File string
	Line int
	Rule string
	Msg  string
}

// hookInput is the part of Claude Code's PostToolUse payload we read.
type hookInput struct {
	ToolInput struct {
		FilePath string `json:"file_path"`
	} `json:"tool_input"`
}
