// Package harness loads the layered, user-editable files around the model and
// assembles them into the session's prompt prefix.
package harness

import "io/fs"

// Harness is the assembled prompt and settings. Static sections end at cache
// breakpoint 1; Dynamic sections (lessons, skills index) end at breakpoint 2.
type Harness struct {
	Static   []string
	Dynamic  []string
	Settings Settings
	Skills   map[string]string  // name -> body, returned by the skill tool
	Profiles map[string]Profile // name -> subagent profile, for the task tool
	Warnings []string
	Hash     string

	lessons string // the lessons section of Dynamic, or ""
	index   string // the skills section of Dynamic, or ""
}

// Settings is harness.json after all layers are merged.
type Settings struct {
	Model         string   `json:"model"`
	Effort        string   `json:"effort"`
	Tools         []string `json:"tools"`
	Allow         []string `json:"allow"`
	Deny          []string `json:"deny"`
	TaskBudget    int      `json:"taskBudget"`
	ContextWindow int      `json:"contextWindow"`
	Test          []string `json:"test"` // shell command patterns whose exit code is a test result
}

// Profile is one profiles/<name>.json: how a subagent started by the task tool runs.
// Empty Model means the parent's; Effort defaults to low and MaxSteps to 30.
type Profile struct {
	Tools      []string `json:"tools"`
	Prompt     string   `json:"prompt"`
	Model      string   `json:"model"`
	Effort     string   `json:"effort"`
	TaskBudget int      `json:"taskBudget"`
	MaxSteps   int      `json:"maxSteps"`
}

// settingsLayer is one harness.json; nil fields were not set by that layer.
type settingsLayer struct {
	Model         *string   `json:"model"`
	Effort        *string   `json:"effort"`
	Tools         *[]string `json:"tools"`
	Allow         *[]string `json:"allow"`
	Deny          *[]string `json:"deny"`
	TaskBudget    *int      `json:"taskBudget"`
	ContextWindow *int      `json:"contextWindow"`
	Test          *[]string `json:"test"`
}

// localFS serves files under root/rel and refuses any path through a link, so a project's
// harness cannot pull files from outside the project into the prompt.
type localFS struct {
	root string
	rel  string
}

// Layer is one harness directory. Later layers override earlier ones per file.
type Layer struct {
	Name    string
	FS      fs.FS
	Project bool // the project's own .clicoder/harness: may not widen the shell allow list
}
