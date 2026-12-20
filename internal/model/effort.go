package model

// ValidEffort reports whether e is an effort level the API accepts.
func ValidEffort(e string) bool {
	switch e {
	case "low", "medium", "high", "xhigh", "max":
		return true
	}
	return false
}
