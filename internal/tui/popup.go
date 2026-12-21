package tui

import (
	"slices"
	"strings"
)

// popupRows is how many items a popup shows at once.
const popupRows = 10

// popupKey handles a key while a popup is open; false means the key goes on to the input.
func popupKey(s State, ev Event) (State, Effect, bool) {
	switch {
	case ev.Key == KeyEsc:
		s.PopOff = s.Pop.Kind == PopSlash || s.Pop.Kind == PopFiles
		s.Pop = Popup{}
	case ev.Key == KeyUp || ev.Key == KeyDown:
		s.Pop = s.Pop.move(ev.Key == KeyUp)
	case ev.Key == KeyEnter && ev.Mod == 0:
		s, ef := choose(s)
		return s, ef, true
	case ev.Key == KeyTab:
		s = fill(s, s.Pop)
	case s.Pop.Kind == PopPalette:
		s.Pop = paletteKey(s.Pop, s.Commands, ev)
	case s.Pop.Kind == PopModels:
		s.Pop = paletteKey(s.Pop, s.Pop.All, ev)
	case s.Pop.Kind != PopAgents:
		return s, Effect{}, false
	}
	return s, Effect{}, true
}

// move selects the item above or below, wrapping, and scrolls to keep it shown.
func (p Popup) move(up bool) Popup {
	n := len(p.Items)
	if n == 0 {
		return p
	}
	step := 1
	if up {
		step = n - 1
	}
	p.Sel = (p.Sel + step) % n
	p.Top = min(p.Top, p.Sel)
	p.Top = max(p.Top, p.Sel-popupRows+1)
	return p
}

// paletteKey edits the palette's own query: typed runes and Backspace.
func paletteKey(p Popup, cmds []Item, ev Event) Popup {
	q := []rune(p.Query)
	switch {
	case ev.Key == KeyRune && ev.Mod&^ModShift == 0:
		q = append(q, ev.Rune)
	case ev.Key == KeyPaste:
		first, _, _ := strings.Cut(newlines(ev.Text), "\n")
		q = append(q, []rune(first)...)
	case ev.Key == KeyBackspace && len(q) > 0:
		q = q[:len(q)-1]
	default:
		return p
	}
	return Popup{Kind: p.Kind, Items: filterItems(cmds, string(q)), Query: string(q), All: p.All}
}

// choose acts on the selected item: a file is inserted, an agent is set, a command runs.
func choose(s State) (State, Effect) {
	p := s.Pop
	if len(p.Items) == 0 {
		return s, Effect{}
	}
	it := p.Items[p.Sel]
	s.Pop = Popup{}
	waits := it.Kind == ItemCustom && strings.Contains(it.Prompt, "$ARGUMENTS")
	if s.Busy && startsTurn(it) && !waits && p.Kind != PopFiles {
		s.Notice = busyNotice // the input stays as typed
		return s, Effect{}
	}
	switch p.Kind {
	case PopFiles:
		return fill(s, p), Effect{}
	case PopAgents:
		s.Agent = it.Name
		return s, Effect{}
	case PopModels:
		return pickModel(s, it)
	case PopSlash:
		s.Input = setInput(s.Input, "")
	}
	if waits {
		if len(s.Input.Buf) > 0 {
			s.Input = s.Input.Sent() // a palette draft stays reachable with ↑
		}
		s.Input = setInput(s.Input, "/"+it.Name+" ") // wait for the arguments instead of running empty
		return s, Effect{}
	}
	return runCommand(s, it, "")
}

// fill completes the input from the selected item: "/name " for a command, "@path " for a file.
func fill(s State, p Popup) State {
	if len(p.Items) == 0 {
		return s
	}
	name := p.Items[p.Sel].Name
	before := s.Input.Text()
	switch p.Kind {
	case PopSlash:
		s.Input = setInput(s.Input, "/"+name+" ")
	case PopFiles:
		e := s.Input
		end := e.Cur
		for end < len(e.Buf) && !isBlank(e.Buf[end]) {
			end++
		}
		ins := "@" + name
		if strings.HasPrefix(before, "!") { // no attachment in a shell command; PowerShell splats "@name"
			ins = name
		}
		if end == len(e.Buf) {
			ins += " "
		}
		s.Input = e.splice(tokenStart(e.Buf, e.Cur), end, []rune(ins))
	default:
		return s
	}
	s, _ = syncPopup(s, before)
	return s
}

// syncPopup opens, filters or closes the slash and "@" popups after the input changed. The first "@"
// asks the run loop for the project files.
func syncPopup(s State, before string) (State, Effect) {
	if s.Input.Text() != before {
		s.PopOff = false
	}
	if s.Pop.dialog() || s.Pop.Kind == PopAgents || s.Connect != nil { // the dialog's answers are no commands
		return s, Effect{}
	}
	kind, query := mention(s.Input)
	var items []Item
	var ef Effect
	switch {
	case s.PopOff:
	case kind == PopSlash:
		items = filterItems(s.Commands, query)
	case kind == PopFiles:
		if s.Files == nil {
			s.Files, ef.NeedFiles = []Item{}, true
		}
		items = filterItems(s.Files, query)
	}
	switch {
	case len(items) == 0:
		s.Pop = Popup{}
	case s.Pop.Kind != kind || s.Pop.Query != query:
		s.Pop = Popup{Kind: kind, Items: items, Query: query}
	}
	return s, ef
}

// mention is the popup the input asks for: slash when it is one word starting with "/", files when
// the word before the cursor starts with "@".
func mention(e Editor) (PopKind, string) {
	if len(e.Buf) > 0 && e.Buf[0] == '/' && !slices.ContainsFunc(e.Buf, isBlank) {
		return PopSlash, string(e.Buf[1:])
	}
	i := tokenStart(e.Buf, e.Cur)
	if i < e.Cur && e.Buf[i] == '@' {
		return PopFiles, string(e.Buf[i+1 : e.Cur])
	}
	return PopNone, ""
}

// tokenStart is where the word ending at cur starts: after a space or a newline.
func tokenStart(buf []rune, cur int) int {
	for cur > 0 && !isBlank(buf[cur-1]) {
		cur--
	}
	return cur
}

func isBlank(r rune) bool { return r == ' ' || r == '\n' || r == '\t' }

// withFiles stores the project file list and refreshes an open "@" popup.
func withFiles(s State, files []string) State {
	s.Files = make([]Item, len(files))
	for i, f := range files {
		s.Files[i] = Item{Name: f, Kind: ItemFile}
	}
	s, _ = syncPopup(s, s.Input.Text())
	return s
}
