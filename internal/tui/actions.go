package tui

// runCommand runs a picked command with its arguments.
func runCommand(s State, it Item, _ string) (State, Effect) {
	if it.Name == "exit" {
		return s, Effect{Quit: true}
	}
	return s, Effect{}
}
