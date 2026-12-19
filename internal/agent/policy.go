package agent

import (
	"encoding/json"
	"strings"
)

// controlOps split a shell command into segments; their presence also defeats allow patterns.
var controlOps = []string{"&&", "||", ";", "|", "&", "`", "$(", "\n", ">", "<"}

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

// Decide applies the policy: deny always wins; allow only covers plain single commands.
func Decide(cfg Config, name string, input json.RawMessage) Decision {
	if name != "shell" {
		return DecideRun
	}
	var in shellArgs
	if err := json.Unmarshal(input, &in); err != nil || in.Command == "" {
		return DecideAsk
	}
	for _, seg := range segments(in.Command) {
		if matchAny(cfg.Deny, seg) {
			return DecideDeny
		}
	}
	if cfg.Yes || (!hasControlOps(in.Command) && matchAny(cfg.Allow, in.Command)) {
		return DecideRun
	}
	return DecideAsk
}

func segments(cmd string) []string {
	segs := []string{cmd}
	for _, op := range controlOps {
		var next []string
		for _, s := range segs {
			next = append(next, strings.Split(s, op)...)
		}
		segs = next
	}
	return segs
}

func hasControlOps(cmd string) bool {
	for _, op := range controlOps {
		if strings.Contains(cmd, op) {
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
