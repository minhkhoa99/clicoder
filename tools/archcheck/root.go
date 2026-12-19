package main

import (
	"errors"
	"os"
	"path/filepath"
)

var errNoModule = errors.New("no go.mod found in this directory or any parent")

// moduleRoot returns the nearest directory at or above dir that holds go.mod.
func moduleRoot(dir string) (string, error) {
	for cur := dir; ; cur = filepath.Dir(cur) {
		if _, err := os.Stat(filepath.Join(cur, "go.mod")); err == nil {
			return cur, nil
		}
		if filepath.Dir(cur) == cur {
			return "", errNoModule
		}
	}
}
