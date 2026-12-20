package harness

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Open opens rel/name under root after checking that no element from root down is a link.
func (l localFS) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	cur := l.root
	for _, part := range strings.Split(path.Join(l.rel, name), "/") {
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		if err != nil {
			return nil, err
		}
		if fi.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			return nil, &fs.PathError{Op: "open", Path: path.Join(l.rel, name), Err: ErrLink}
		}
	}
	return os.Open(cur)
}
