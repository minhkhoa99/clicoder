package tui

// console is the terminal: raw mode is on from openConsole until Restore.
type console interface {
	Size() (w, h int, err error)
	Read() ([]Event, error) // blocks; KeyResize events carry the new size
	Write(p []byte) (int, error)
	Restore() error
	Suspend() error // stop reading input and leave raw mode and the full screen, for an external program
	Resume() error  // undo Suspend
}
