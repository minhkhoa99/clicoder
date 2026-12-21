package tool

import (
	"clicoder/internal/model"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
)

const maxSnapshot = 1 << 20 // a bigger file is not kept: /undo reports it cannot restore it

// Snapshot is the file an edit or write call is about to change, as it is now, so /undo can put it back.
// ok is false for other tools, bad input, or a path outside root: the call will not change a file.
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
	}
	if path == "" {
		return model.FileBefore{}, false
	}
	p, err := Resolve(root, path)
	if err != nil || protected(root, p) { // the call is refused; /undo must not write there either
		return model.FileBefore{}, false
	}
	return keep(p), true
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
