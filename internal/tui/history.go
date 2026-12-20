package tui

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	histKeep    = 500  // entries kept per project
	histMax     = 2000 // lines before the file is rewritten
	histRewrite = 1000 // lines kept when it is
	// histEntryMax is the largest text kept: a huge paste is not worth recalling, and it would make
	// every start read it.
	histEntryMax = 16 << 10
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
		_ = rewriteHistory(path, lines, int64(len(b))) // a failed trim only means the file stays long
	}
	var out []string
	for _, l := range lines {
		var h histEntry
		if json.Unmarshal([]byte(l), &h) == nil && sameDir(h.Cwd, cwd) {
			out = append(out, h.Text)
		}
	}
	return out[max(len(out)-histKeep, 0):], nil
}

// appendHistory adds one sent text to the file, creating its folder. Texts over histEntryMax are skipped.
func appendHistory(path, cwd, text string) error {
	if len(text) > histEntryMax {
		return nil
	}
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

// rewriteHistory replaces the file with lines through a temp file, unless the file is no longer size
// bytes: then another clicoder appended to it and the trim waits for a later start.
func rewriteHistory(path string, lines []string, size int64) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+"*.tmp")
	if err != nil {
		return err
	}
	_, err = tmp.WriteString(strings.Join(lines, "\n") + "\n")
	err = errors.Join(err, tmp.Close())
	if fi, serr := os.Stat(path); err == nil && serr == nil && fi.Size() == size {
		err = os.Rename(tmp.Name(), path)
	}
	_ = os.Remove(tmp.Name()) // gone after a rename; otherwise the trim is dropped
	return err
}

// sameDir reports whether two project folders are the same; Windows paths ignore case.
func sameDir(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return a == b
}
