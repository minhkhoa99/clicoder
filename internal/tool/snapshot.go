package tool

import (
	"clicoder/internal/model"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

const maxSnapshot = 1 << 20 // a bigger file is not kept: /undo reports it cannot restore it

// Snapshot is the file an edit or write call is about to change, as it is now, so /undo can put it back.
// ok is false for other tools, bad input, or a path outside root: the call will not change a file. A shell
// call gives a mark instead: /undo cannot undo it.
func Snapshot(root, name string, input json.RawMessage) (model.FileBefore, bool) {
	var path string
	switch name {
	case "edit":
		var a editArgs
		if decode(input, &a) != nil {
			return model.FileBefore{}, false
		}
		path = a.Path
	case "write":
		var a writeArgs
		if decode(input, &a) != nil {
			return model.FileBefore{}, false
		}
		path = a.Path
	case "shell":
		return model.FileBefore{Shell: true}, true
	}
	if path == "" {
		return model.FileBefore{}, false
	}
	p, err := Resolve(root, path)
	if err != nil || protected(root, p) { // the call is refused; /undo must not write there either
		return model.FileBefore{}, false
	}
	fb := keep(p)
	if !fb.Existed && !fb.Skipped {
		fb.Dir = newDir(root, p)
	}
	return fb, true
}

// newDir is the topmost folder above p, inside root, that does not exist yet; "" when p's folder exists.
func newDir(root, p string) string {
	top := ""
	root, _ = filepath.Abs(root) // Resolve already made it absolute once
	for d := filepath.Dir(p); inside(root, d) && d != root; d = filepath.Dir(d) {
		if _, err := os.Stat(d); err == nil {
			break
		}
		top = d
	}
	return top
}

// keep reads the file at absolute path p; a missing file did not exist, one it cannot keep is Skipped.
func keep(p string) model.FileBefore {
	fb := model.FileBefore{Path: p, Existed: true}
	info, err := os.Stat(p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		fb.Existed = false
		return fb
	case err != nil || !info.Mode().IsRegular() || info.Size() > maxSnapshot: // a FIFO would block
		fb.Skipped = true
		return fb
	}
	if fb.Content, err = os.ReadFile(p); err != nil {
		fb.Content, fb.Skipped = nil, true
	}
	return fb
}
