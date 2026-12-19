// Command archcheck enforces clicoder's file-layout, size and import rules.
package main

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func main() {
	if err := chdirModuleRoot(); err != nil {
		fmt.Fprintln(os.Stderr, "archcheck:", err)
		os.Exit(1)
	}
	if len(os.Args) > 1 && os.Args[1] == "--hook" {
		os.Exit(runHook(os.Stdin, os.Stderr, os.ReadFile))
	}
	vs, err := checkTree(".")
	if err != nil {
		fmt.Fprintln(os.Stderr, "archcheck:", err)
		os.Exit(1)
	}
	report(os.Stderr, vs)
	if len(vs) > 0 {
		os.Exit(1)
	}
}

var skipDirs = map[string]bool{".git": true, ".superpowers": true, ".clicoder": true, "bin": true, "testdata": true}

func checkTree(root string) ([]Violation, error) {
	var vs []Violation
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && skipDirs[d.Name()] {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") {
			return nil
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		vs = append(vs, checkSource(p, src)...)
		return nil
	})
	return vs, err
}

// checkSource runs every rule on one file, deriving its package path from its directory.
func checkSource(path string, src []byte) []Violation {
	vs := CheckFile(path, src)
	f, err := parser.ParseFile(token.NewFileSet(), path, src, parser.ImportsOnly)
	if err != nil {
		return vs
	}
	imports := make([]string, 0, len(f.Imports))
	for _, i := range f.Imports {
		if s, err := strconv.Unquote(i.Path.Value); err == nil {
			imports = append(imports, s)
		}
	}
	pkg := module + "/" + filepath.ToSlash(filepath.Dir(path))
	for _, v := range CheckImports(pkg, imports) {
		v.File = path
		vs = append(vs, v)
	}
	return vs
}

// chdirModuleRoot makes package paths and hook file paths relative to the module root,
// whatever directory archcheck was started from.
func chdirModuleRoot() error {
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	root, err := moduleRoot(wd)
	if err != nil {
		return err
	}
	return os.Chdir(root)
}
