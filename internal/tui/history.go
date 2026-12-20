package tui

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	histKeep    = 500  // entries kept per project
	histMax     = 2000 // lines before the file is rewritten
	histRewrite = 1000 // lines kept when it is
)

// loadHistory returns the last entries sent from cwd, oldest first. A missing file is no history.
// When the file has grown past histMax lines it is rewritten with its newest histRewrite.
func loadHistory(path, cwd string) ([]string, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(lines) > histMax {
		lines = lines[len(lines)-histRewrite:]
		_ = rewriteHistory(path, lines) // a failed trim only means the file stays long
	}
	var out []string
	for _, l := range lines {
		var h histEntry
		if json.Unmarshal([]byte(l), &h) == nil && h.Cwd == cwd {
			out = append(out, h.Text)
		}
	}
	return out[max(len(out)-histKeep, 0):], nil
}

// appendHistory adds one sent text to the file, creating its folder.
func appendHistory(path, cwd, text string) error {
	b, err := json.Marshal(histEntry{Cwd: cwd, Text: text})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(append(b, '\n'))
	return errors.Join(err, f.Close())
}

// rewriteHistory replaces the file with lines, through a temp file.
func rewriteHistory(path string, lines []string) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
