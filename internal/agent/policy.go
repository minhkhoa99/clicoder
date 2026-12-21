package agent

import (
	"clicoder/internal/model"
	"encoding/json"
	"strings"
)

// separators split a command into segments for deny checks. PowerShell also runs
// (...), @(...), {...} and a bare CR as code, so they split too.
var separators = []string{"&&", "||", ";", "|", "&", "`", "$(", "(", ")", "{", "}", "\n", ">", "<"}

// safeChars are the only characters an auto-allowed command may contain.
const safeChars = " -_./\\:=,+"

// riskyFlags make allow-listed go/git commands run programs or write files anywhere.
// Matched without leading dashes; long names also match git's unambiguous abbreviations.
var riskyFlags = []string{
	"exec", "toolexec", "vettool", "o", "output", "c", "git-dir", "work-tree", "ext-diff",
	"textconv", "upload-pack", "receive-pack", "exec-path", "config-env", "coverprofile", "cpuprofile",
	"memprofile", "blockprofile", "mutexprofile", "trace", "outputdir", "modfile", "overlay",
	"ldflags", "gcflags", "asmflags", "gccgoflags",
}

// runsAnything are programs and subcommands that run whatever their arguments say: "always" is never
// offered for them.
var runsAnything = map[string]bool{
	"cmd": true, "powershell": true, "pwsh": true, "sh": true, "bash": true, "zsh": true, "wsl": true,
	"python": true, "python3": true, "py": true, "node": true, "deno": true, "bun": true, "ruby": true,
	"perl": true, "php": true, "env": true, "sudo": true, "xargs": true, "npx": true, "start": true,
	"submodule": true, "bisect": true, "rebase": true, "exec": true, "eval": true,
}

// Match reports whether cmd matches pattern, where * matches any run of characters.
// Case-insensitive: Windows commands are.
func Match(pattern, cmd string) bool {
	p, s := strings.ToLower(pattern), strings.ToLower(strings.TrimSpace(cmd))
	parts := strings.Split(p, "*")
	if !strings.HasPrefix(s, parts[0]) {
		return false
	}
	s = s[len(parts[0]):]
	for i, part := range parts[1:] {
		if i == len(parts)-2 {
			return strings.HasSuffix(s, part) && len(s) >= len(part)
		}
		j := strings.Index(s, part)
		if j < 0 {
			return false
		}
		s = s[j+len(part):]
	}
	return s == ""
}

// Decide applies the policy of cfg.Mode: deny always wins; allow only covers plain commands made
// of safe characters with no risky flags. Deny is a guard rail, not a sandbox.
func Decide(cfg Config, name string, input json.RawMessage) Decision {
	switch {
	case name == "shell":
		return decideShell(cfg, input)
	case name != "edit" && name != "write":
		return DecideRun
	case cfg.Mode == model.PermAsk:
		return DecideAsk
	case cfg.Mode == model.PermPlan:
		return DecideReadOnly
	}
	return DecideRun
}

// decideShell: deny blocks; plan mode always asks; bypass or --yes runs; allow runs safe commands.
func decideShell(cfg Config, input json.RawMessage) Decision {
	var in shellArgs
	if err := json.Unmarshal(input, &in); err != nil || in.Command == "" {
		return DecideAsk
	}
	for _, seg := range segments(in.Command) {
		if matchAny(cfg.Deny, seg) {
			return DecideDeny
		}
	}
	switch {
	case cfg.Mode == model.PermPlan:
		return DecideAsk
	case cfg.Yes || cfg.Mode == model.PermBypass || safeCommand(in.Command) && matchAny(cfg.Allow, in.Command):
		return DecideRun
	}
	return DecideAsk
}

// segments splits cmd at separators and control characters and normalizes spacing.
func segments(cmd string) []string {
	cmd = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return '\n'
		}
		return r
	}, cmd)
	segs := []string{cmd}
	for _, op := range separators {
		var next []string
		for _, s := range segs {
			next = append(next, strings.Split(s, op)...)
		}
		segs = next
	}
	for i, s := range segs {
		segs[i] = strings.TrimLeft(strings.Join(strings.Fields(s), " "), "@.")
	}
	return segs
}

func safeCommand(cmd string) bool {
	for _, r := range cmd {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune(safeChars, r)
		if !ok {
			return false
		}
	}
	for _, tok := range strings.Fields(cmd) {
		if riskyFlag(tok) {
			return false
		}
	}
	return true
}

func riskyFlag(tok string) bool {
	if !strings.HasPrefix(tok, "-") {
		return false
	}
	long := strings.HasPrefix(tok, "--")
	name, _, _ := strings.Cut(strings.ToLower(strings.TrimLeft(tok, "-")), "=")
	for _, f := range riskyFlags {
		if name == f || long && len(name) >= 2 && len(f) > 1 && strings.HasPrefix(f, name) {
			return true
		}
	}
	return false
}

func matchAny(patterns []string, cmd string) bool {
	for _, p := range patterns {
		if Match(p, cmd) {
			return true
		}
	}
	return false
}

// ModeNote is the line put before the user's text when the model must learn of a mode change:
// entering plan mode, or leaving it. The first turn says so only for plan mode. The other modes
// look alike to the model: they differ only in what asks the user.
func ModeNote(prev, cur model.PermMode, first bool) string {
	plan, wasPlan := cur == model.PermPlan, prev == model.PermPlan
	switch {
	case plan && (first || !wasPlan):
		return "[Plan mode: read-only. Explore and reply with a plan; do not edit files.]\n"
	case !plan && wasPlan && !first:
		return "[Build mode: you may edit files and run commands.]\n"
	}
	return ""
}
