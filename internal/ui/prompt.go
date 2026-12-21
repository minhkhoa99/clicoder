package ui

import (
	"clicoder/internal/model"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
)

// ReadLine shows the REPL prompt and returns one line without its line ending.
// It returns ctx.Err() when ctx is cancelled first.
func (p *Prompter) ReadLine(ctx context.Context) (string, error) {
	fmt.Fprint(p.Out, "> ")
	return p.next(ctx)
}

// Approve asks y/N for one tool call; anything but y/yes is no.
func (p *Prompter) Approve(ctx context.Context, name string, input json.RawMessage) (model.Approval, error) {
	var in commandArgs
	what := string(input)
	if json.Unmarshal(input, &in) == nil && in.Command != "" {
		what = in.Command
	}
	if strings.IndexFunc(what, unicode.IsControl) >= 0 {
		what = strconv.Quote(what) // a CR or escape code could hide part of the command
	}
	fmt.Fprintf(p.Out, "\nallow %s: %s ? [y/N] ", name, what)
	ans, err := p.next(ctx)
	if err != nil {
		return model.Approval{}, err
	}
	ans = strings.ToLower(strings.TrimSpace(ans))
	return model.Approval{Allow: ans == "y" || ans == "yes"}, nil
}

// next waits for one line or ctx. Reads run in the background because a blocked
// terminal read cannot be interrupted; an abandoned one is reused, never duplicated.
// Callers never read concurrently (approvals are serialized and only happen mid-turn).
func (p *Prompter) next(ctx context.Context) (string, error) {
	if p.pending == nil {
		ch := make(chan lineResult, 1)
		go func() {
			s, err := p.line()
			ch <- lineResult{s, err}
		}()
		p.pending = ch
	}
	select {
	case r := <-p.pending:
		p.pending = nil
		return r.line, r.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func (p *Prompter) line() (string, error) {
	s, err := p.In.ReadString('\n')
	if errors.Is(err, io.EOF) && s != "" {
		err = nil
	}
	if err != nil {
		return "", err
	}
	// PowerShell pipes UTF-8 with a BOM; it is never part of what the user typed.
	return strings.TrimRight(strings.TrimPrefix(s, "\uFEFF"), "\r\n"), nil
}
