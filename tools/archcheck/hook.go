package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// runHook checks the file named in a PostToolUse payload. Exit 2 reports violations to Claude.
func runHook(in io.Reader, errOut io.Writer, read func(string) ([]byte, error)) int {
	var h hookInput
	if err := json.NewDecoder(in).Decode(&h); err != nil {
		fmt.Fprintln(errOut, "archcheck: bad hook input:", err)
		return 1
	}
	path := relToCwd(h.ToolInput.FilePath)
	if !strings.HasSuffix(path, ".go") || strings.Contains(filepath.ToSlash(path), "testdata/") {
		return 0
	}
	src, err := read(path)
	if err != nil {
		fmt.Fprintln(errOut, "archcheck:", err)
		return 1
	}
	vs := checkSource(path, src)
	report(errOut, vs)
	if len(vs) > 0 {
		return 2
	}
	return 0
}

func relToCwd(p string) string {
	if !filepath.IsAbs(p) {
		return p
	}
	wd, err := os.Getwd()
	if err != nil {
		return p
	}
	if rel, err := filepath.Rel(wd, p); err == nil {
		return rel
	}
	return p
}

func report(w io.Writer, vs []Violation) {
	for _, v := range vs {
		fmt.Fprintf(w, "%s:%d: [%s] %s\n", v.File, v.Line, v.Rule, v.Msg)
	}
}
