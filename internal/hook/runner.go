package hook

import (
	"clicoder/internal/model"
	"context"
	"encoding/json"
	"fmt"
	"path"
	"strings"
	"time"
)

const (
	defaultTimeout = 10 * time.Second
	maxReason      = 4096
	maxWarnStderr  = 200
)

// Register adds a handler for every spec. Specs come from Load, so their events are valid.
func (r Runner) Register(b *Bus, specs []Spec) {
	for _, s := range specs {
		if n, ok := ParseName(s.Event); ok {
			b.On(n, r.Handler(s))
		}
	}
}

// Handler runs s.Command with the payload as JSON on stdin. Exit 0 continues; exit 2
// blocks with stderr as the reason; anything else warns the user and continues.
func (r Runner) Handler(s Spec) Handler {
	timeout := defaultTimeout
	if s.Timeout > 0 {
		timeout = time.Duration(s.Timeout) * time.Second
	}
	return func(ctx context.Context, p Payload) Result {
		if !matches(s, p) {
			return Result{}
		}
		stdin, err := json.Marshal(p)
		if err != nil {
			r.warn(s, err.Error())
			return Result{}
		}
		c := model.Command{Dir: r.Dir, Line: s.Command, Stdin: stdin, Timeout: timeout, SplitStderr: true}
		res, err := r.Exec(ctx, c)
		switch {
		case ctx.Err() != nil:
			return Result{}
		case err != nil:
			r.warn(s, err.Error())
		case res.TimedOut:
			r.warn(s, "timed out after "+timeout.String())
		case res.Code == 2:
			return Result{Block: true, Reason: clip(strings.TrimSpace(res.Stderr), maxReason)}
		case res.Code != 0:
			r.warn(s, fmt.Sprintf("exit %d: %s", res.Code, clip(strings.TrimSpace(res.Stderr), maxWarnStderr)))
		}
		return Result{}
	}
}

// matches applies s.Match to the tool name of tool events; other events always match.
func matches(s Spec, p Payload) bool {
	if s.Match == "" || p.Event != PreTool.Event() && p.Event != PostTool.Event() {
		return true
	}
	ok, err := path.Match(s.Match, p.Tool)
	return err == nil && ok
}

func (r Runner) warn(s Spec, msg string) {
	if r.Warn != nil {
		r.Warn("hook " + s.Event + " `" + clip(s.Command, maxWarnStderr) + "`: " + msg)
	}
}

// clip cuts s to at most n bytes.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
