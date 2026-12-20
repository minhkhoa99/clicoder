package session

import (
	"bufio"
	"clicoder/internal/model"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// List returns dir's top-level sessions (not subagents'), newest first. Unreadable logs are skipped.
func List(dir string) ([]Summary, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	if err != nil {
		return nil, fmt.Errorf("session list: %w", err)
	}
	out := make([]Summary, 0, len(paths))
	for _, p := range paths {
		s, ok := summarize(p)
		if ok {
			out = append(out, s)
		}
	}
	slices.SortFunc(out, func(a, b Summary) int { return b.At.Compare(a.At) })
	return out, nil
}

// summarize reads a log only up to its first user message.
func summarize(path string) (Summary, bool) {
	f, err := os.Open(path)
	if err != nil {
		return Summary{}, false
	}
	defer func() { _ = f.Close() }() // read-only
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), maxLine)
	s := Summary{ID: strings.TrimSuffix(filepath.Base(path), ".jsonl")}
	for first := true; sc.Scan(); first = false {
		var e Event
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			return s, !first
		}
		switch {
		case first && (e.Start == nil || e.Start.Parent != ""):
			return s, false // not a session start, or a subagent's log
		case first:
			s.At, s.Model = e.At, e.Start.Model
		case e.Kind == KindUser && e.Msg != nil:
			s.Task = firstText(*e.Msg)
			return s, true
		}
	}
	return s, s.Model != ""
}

func firstText(m model.Message) string {
	for _, b := range m.Blocks {
		if b.Kind == model.BlockText {
			return b.Text
		}
	}
	return ""
}

// Fork copies session id's log to a new session and returns the new id. The fork shares the
// history up to now; from then on each log grows on its own.
func Fork(dir, id string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, id+".jsonl"))
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("session fork %s: %w", id, ErrNotFound)
	}
	if err != nil {
		return "", fmt.Errorf("session fork: %w", err)
	}
	nid := NewID()
	f, err := os.OpenFile(filepath.Join(dir, nid+".jsonl"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", fmt.Errorf("session fork: %w", err)
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		return "", fmt.Errorf("session fork: %w", err)
	}
	return nid, nil
}
