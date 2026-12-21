package agent

import (
	"clicoder/internal/model"
	"context"
	"encoding/json"
	"strings"
)

// ask asks the user about one call, unless an earlier "always" covers it, and records a new "always".
func (a *Agent) ask(ctx context.Context, call model.Block) (model.Approval, error) {
	g := a.grants()
	g.mu.Lock()
	defer g.mu.Unlock()
	cmd := shellCommand(call)
	if g.covers(call.ToolName, cmd) {
		return model.Approval{Allow: true}, nil
	}
	ans, err := a.Approver.Approve(ctx, call.ToolName, call.Input)
	if err != nil || !ans.Allow || !ans.Always {
		return ans, err
	}
	switch call.ToolName {
	case "edit", "write":
		g.edits = true
	case "shell":
		if p := ShellPattern(cmd); p != "" {
			g.shell = append(g.shell, p)
		}
	}
	return ans, nil
}

func (a *Agent) grants() *grants {
	if a.shared != nil {
		return a.shared
	}
	return &a.perm
}

// covers reports whether a grant allows the call; a shell grant is checked like an allow pattern.
func (g *grants) covers(name, cmd string) bool {
	switch name {
	case "edit", "write":
		return g.edits
	case "shell":
		return safeCommand(cmd) && matchAny(g.shell, cmd)
	}
	return false
}

func shellCommand(call model.Block) string {
	if call.ToolName != "shell" {
		return ""
	}
	var in struct{ Command string }
	_ = json.Unmarshal(call.Input, &in) // bad input: no command, never covered
	return in.Command
}

// ShellPattern is what "always allow" grants for a command: its first two words then *, "" when the
// command is one an allow pattern could never cover.
func ShellPattern(command string) string {
	if !safeCommand(command) {
		return ""
	}
	f := strings.Fields(command)
	if len(f) == 0 {
		return ""
	}
	return strings.Join(f[:min(2, len(f))], " ") + "*"
}
