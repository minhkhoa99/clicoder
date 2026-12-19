package main

// lineResult carries one prompt read back from the reader goroutine.
type lineResult struct {
	line string
	err  error
}
