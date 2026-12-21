package tui

//go:generate stringer -type=Key

// ColorMode is how many colors the terminal takes.
type ColorMode uint8

const (
	ColorTrue ColorMode = iota // 24-bit
	Color256
)

// Key is the kind of an input event.
type Key uint8

const (
	KeyNone Key = iota
	KeyRune
	KeyEnter
	KeyTab
	KeyBackspace
	KeyDelete
	KeyEsc
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyHome
	KeyEnd
	KeyPgUp
	KeyPgDn
	KeyPaste
	KeyResize
	KeyWheelUp
	KeyWheelDown
	KeyClick // the left button went down
)

// Mod is a set of modifier keys.
type Mod uint8

const (
	ModShift Mod = 1
	ModAlt   Mod = 2
	ModCtrl  Mod = 4
)

// Action is what an editor key asks the app to do.
type Action uint8

const (
	ActNone Action = iota
	ActSubmit
)

// ItemKind is where a popup item comes from.
type ItemKind uint8

const (
	ItemBuiltin ItemKind = iota
	ItemCustom
	ItemFile
	ItemAgent
	ItemModel
	ItemNoKey // a model whose provider's key env var is empty
)

// PopKind is which popup is open.
type PopKind uint8

const (
	PopNone PopKind = iota
	PopSlash
	PopPalette
	PopFiles
	PopAgents
	PopModels // /models: a dialog like the palette
)

// AgentKind is the kind of an AgentEvent.
type AgentKind uint8

const (
	AgentText AgentKind = iota
	AgentTool
	AgentAsk
	AgentWarn
	AgentEnd
	AgentModels // the /connect model list came (Providers.Fetch)
	AgentSaved  // /connect saved the provider (Providers.Save)
	AgentToolEnd
	AgentUndoAsk // /undo needs the user's yes: List holds why
	AgentUndone  // /undo is done: Text is the turn's message, back in the input box
)

// EntryKind is the kind of a transcript Entry.
type EntryKind uint8

const (
	EntryUser EntryKind = iota
	EntryAI
	EntryTool
	EntryNote
	EntryErr
)
