package model

import "slices"

const maxRecent = 10

// PushRecent puts id first in a list of recently used models, without duplicates, keeping the newest 10.
func PushRecent(recent []string, id string) []string {
	out := append([]string{id}, slices.DeleteFunc(slices.Clone(recent), func(s string) bool { return s == id })...)
	return out[:min(len(out), maxRecent)]
}
