package ui

import (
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
func (p *Prompter) ReadLine() (string, error) {
	fmt.Fprint(p.Out, "> ")
	return p.line()
}

// Approve asks y/N for one tool call; anything but y/yes is no.
func (p *Prompter) Approve(_ context.Context, name string, input json.RawMessage) (bool, error) {
	var in commandArgs
	what := string(input)
	if json.Unmarshal(input, &in) == nil && in.Command != "" {
		what = in.Command
	}
	if strings.IndexFunc(what, unicode.IsControl) >= 0 {
		what = strconv.Quote(what) // a CR or escape code could hide part of the command
	}
	fmt.Fprintf(p.Out, "\nallow %s: %s ? [y/N] ", name, what)
	ans, err := p.line()
	if err != nil {
		return false, err
	}
	ans = strings.ToLower(strings.TrimSpace(ans))
	return ans == "y" || ans == "yes", nil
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
