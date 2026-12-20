//go:build linux || freebsd || netbsd || openbsd || dragonfly

package tui

// ttyPath is the terminal to read keys from: the /dev/tty alias works with the poller here.
func ttyPath(uintptr) string { return "/dev/tty" }
