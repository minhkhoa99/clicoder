package tui

// console is the terminal: raw mode is on from openConsole until Restore.
type console interface {
	Size() (w, h int, err error)
	Read() ([]Event, error) // blocks; KeyResize events carry the new size
	Write(p []byte) (int, error)
	Restore() error
}
