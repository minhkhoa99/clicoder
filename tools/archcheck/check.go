package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
)

const (
	maxFileLines = 250
	maxFuncLines = 50
)

// CheckFile applies the file-layout and size rules to one Go source file.
func CheckFile(path string, src []byte) []Violation {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, parser.SkipObjectResolution)
	if err != nil {
		return []Violation{{File: path, Rule: "parse", Msg: err.Error()}}
	}
	base := filepath.Base(path)
	if strings.HasSuffix(base, "_string.go") && ast.IsGenerated(f) {
		return nil
	}
	vs := checkSize(fset, path, src, f)
	if strings.HasSuffix(base, "_test.go") {
		return vs
	}
	return append(vs, checkLayout(fset, path, kindOf(base), f)...)
}

func kindOf(base string) string {
	name := strings.TrimSuffix(base, ".go")
	for _, k := range []string{"types", "enums", "ports", "errors"} {
		if name == k || strings.HasPrefix(name, k+"_") {
			return k
		}
	}
	return "logic"
}

func checkSize(fset *token.FileSet, path string, src []byte, f *ast.File) []Violation {
	var vs []Violation
	if n := strings.Count(string(src), "\n"); n > maxFileLines {
		vs = append(vs, Violation{path, n, "size", "file has more than 250 lines"})
	}
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		start, end := fset.Position(fn.Pos()).Line, fset.Position(fn.End()).Line
		if end-start+1 > maxFuncLines {
			vs = append(vs, Violation{path, start, "size", "func " + fn.Name.Name + " has more than 50 lines"})
		}
	}
	return vs
}

func checkLayout(fset *token.FileSet, path, kind string, f *ast.File) []Violation {
	var vs []Violation
	add := func(n ast.Node, msg string) {
		vs = append(vs, Violation{path, fset.Position(n.Pos()).Line, "file-layout", msg})
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncDecl:
			if kind != "logic" {
				add(n, "funcs are not allowed in "+kind+".go")
			}
		case *ast.TypeSpec:
			checkTypeSpec(n, kind, add)
		case *ast.GenDecl:
			checkGenDecl(n, kind, add)
		}
		return true
	})
	return vs
}

func checkTypeSpec(n *ast.TypeSpec, kind string, add func(ast.Node, string)) {
	switch kind {
	case "logic":
		add(n, "type "+n.Name.Name+" must be declared in types.go, enums.go, ports.go or errors.go")
	case "errors":
		add(n, "errors.go holds only sentinel error vars")
	case "ports":
		if _, ok := n.Type.(*ast.InterfaceType); !ok {
			add(n, "ports.go holds only interfaces")
		}
	case "types":
		if _, ok := n.Type.(*ast.InterfaceType); ok {
			add(n, "interfaces go in ports.go")
		}
	case "enums":
		switch n.Type.(type) {
		case *ast.StructType, *ast.InterfaceType:
			add(n, "enums.go holds only enum types and their consts")
		}
	}
}

// checkGenDecl rejects var/const declarations a definition file may not hold.
func checkGenDecl(n *ast.GenDecl, kind string, add func(ast.Node, string)) {
	bad := map[string][]token.Token{
		"types":  {token.VAR, token.CONST},
		"enums":  {token.VAR},
		"ports":  {token.VAR, token.CONST},
		"errors": {token.CONST},
	}[kind]
	for _, tok := range bad {
		if n.Tok == tok {
			add(n, tok.String()+" declarations are not allowed in "+kind+".go")
		}
	}
}
