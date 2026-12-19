package tool

import (
	"path"
	"strings"
)

// globMatch matches glob against the slash-separated path rel. A glob without "/" matches
// the base name at any depth; otherwise it matches the whole path, with "**" for any dirs.
func globMatch(glob, rel string) bool {
	if !strings.Contains(glob, "/") {
		ok, _ := path.Match(glob, path.Base(rel))
		return ok
	}
	return matchParts(strings.Split(glob, "/"), strings.Split(rel, "/"))
}

func matchParts(g, r []string) bool {
	for len(g) > 0 {
		if g[0] == "**" {
			return matchAnyDepth(g[1:], r)
		}
		if len(r) == 0 {
			return false
		}
		if ok, _ := path.Match(g[0], r[0]); !ok {
			return false
		}
		g, r = g[1:], r[1:]
	}
	return len(r) == 0
}

// matchAnyDepth matches g against r with zero or more leading directories of r skipped.
func matchAnyDepth(g, r []string) bool {
	for i := 0; i <= len(r); i++ {
		if matchParts(g, r[i:]) {
			return true
		}
	}
	return false
}
