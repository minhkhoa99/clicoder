package tool

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"strings"
)

const maxPreview = 1 << 20 // larger files get no preview

// Preview is what an edit or write call would change: the file's text now, and after the call. ok is false for
// other tools, bad input, a file over 1 MiB, or an edit that would fail. It only reads.
func Preview(root, name string, input json.RawMessage) (path, before, after string, ok bool) {
	switch name {
	case "edit":
		var a editArgs
		if decode(input, &a) != nil || a.Path == "" || a.Old == nil || a.New == nil {
			return "", "", "", false
		}
		before, ok = current(root, a.Path)
		after, ok = applyEdit(before, *a.Old, *a.New, ok)
		return a.Path, before, after, ok
	case "write":
		var a writeArgs
		if decode(input, &a) != nil || a.Path == "" || a.Content == nil {
			return "", "", "", false
		}
		before, ok = current(root, a.Path)
		return a.Path, before, *a.Content, ok
	}
	return "", "", "", false
}

// current is the file's text, "" when it does not exist yet.
func current(root, rel string) (string, bool) {
	p, err := Resolve(root, rel)
	if err != nil {
		return "", false
	}
	info, err := os.Stat(p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", true
	case err != nil || !info.Mode().IsRegular() || info.Size() > maxPreview: // a FIFO would block
		return "", false
	}
	b, err := os.ReadFile(p)
	return string(b), err == nil
}

// applyEdit is s after edit's one replacement; an empty old creates the file, so s must be empty.
func applyEdit(s, old, repl string, ok bool) (string, bool) {
	switch {
	case !ok:
		return "", false
	case old == "":
		return repl, s == ""
	case strings.Contains(s, "\r\n"):
		old, repl = crlfOld(s, old), toCRLF(repl)
	}
	if strings.Count(s, old) != 1 {
		return "", false
	}
	return strings.Replace(s, old, repl, 1), true
}
