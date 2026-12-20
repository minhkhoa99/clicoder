package tui

import (
	"clicoder/internal/model"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

var (
	providerName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
	envName      = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)
)

// startConnect opens the /connect dialog; not while a turn runs, whose requests read the providers.
func startConnect(s State) State {
	if s.Busy {
		s.Notice = busyNotice
		return s
	}
	s.Connect = &Connect{Step: 1}
	s.Input = setInput(s.Input, "")
	return s
}

// connectKey answers the dialog: Enter takes the step's answer, Esc closes it. Other keys edit the input,
// or the model list's query, as usual.
func connectKey(s State, ev Event) (State, Effect, bool) {
	switch {
	case ev.Key == KeyEsc:
		s, ef := cancelConnect(s)
		return s, ef, true
	case ev.Key == KeyRune && ev.Rune == 'p' && ev.Mod == ModCtrl:
		return s, Effect{}, true // no palette over the dialog: its Enter and Esc belong to the dialog
	case ev.Key == KeyEnter && ev.Mod == ModShift:
		return s, Effect{}, true // an answer is one line
	case ev.Key == KeyEnter: // Ctrl+Enter too: it must never send an answer, maybe a pasted key, as a message
		s, ef := connectEnter(s)
		return s, ef, true
	}
	return s, Effect{}, false
}

// cancelConnect closes the dialog and stops a model list request still running.
func cancelConnect(s State) (State, Effect) {
	s.Connect, s.Pop = nil, Popup{}
	s.Input = setInput(s.Input, "")
	return s, Effect{StopFetch: true}
}

// connectEnter checks the step's answer and moves on; a bad answer stays in the input with a notice. The
// answers never enter the history: a URL can hold a token.
func connectEnter(s State) (State, Effect) {
	c := *s.Connect
	text := strings.TrimSpace(s.Input.Text())
	if c.Step == 4 {
		return connectModel(s, c, text)
	}
	var msg string
	switch c.Step {
	case 1:
		c.Name, msg = validName(text)
	case 2:
		c.URL, msg = validURL(text)
	case 3:
		_, msg = validKeyEnv(text)
		c.KeyEnv = text
	}
	if msg != "" {
		s.Notice = msg
		return s, Effect{}
	}
	c.Step++
	s.Input = setInput(s.Input, "")
	var ef Effect
	switch c.Step {
	case 3:
		s.Input = setInput(s.Input, strings.ToUpper(strings.NewReplacer(".", "_", "-", "_").Replace(c.Name))+"_API_KEY")
	case 4:
		f := c
		ef.Fetch, c.Fetching = &f, true
	}
	s.Connect = &c
	return s, ef
}

// connectModel takes the model: the item chosen in the list, else what was typed, and asks to save.
func connectModel(s State, c Connect, typed string) (State, Effect) {
	if s.Pop.Kind == PopModels {
		typed = strings.TrimSpace(s.Pop.Query)
		if len(s.Pop.Items) > 0 {
			typed = s.Pop.Items[s.Pop.Sel].Name
		}
	}
	switch {
	case s.Busy:
		s.Notice = busyNotice
		return s, Effect{}
	case typed == "":
		s.Notice = "type the model id"
		return s, Effect{}
	case strings.IndexFunc(typed, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0:
		s.Notice = "model id: no spaces or control characters"
		return s, Effect{}
	}
	c.Model, c.Fetching = typed, false
	s.Connect = &c // the list and the input stay until the save succeeds
	return s, Effect{Save: &c}
}

// connectList shows the provider's models to choose from, or why they could not be listed.
func connectList(s State, ev AgentEvent) State {
	if s.Connect == nil || !s.Connect.Fetching || ev.URL != s.Connect.URL {
		return s // cancelled, the model was typed first, or the answer to an earlier /connect
	}
	c := *s.Connect
	c.Fetching = false
	s.Connect = &c
	if ev.Text != "" {
		s.Notice = "type the model id: could not list models (" + ev.Text + ")" // what to do first: a long error is cut
		return s
	}
	items := make([]Item, 0, len(ev.List))
	for _, m := range ev.List {
		items = append(items, Item{Name: m, Kind: ItemModel})
	}
	q := s.Input.Text()
	s.Pop = Popup{Kind: PopModels, Items: filterItems(items, q), Query: q, All: items}
	s.Input = setInput(s.Input, "")
	return s
}

// connectSaved ends the dialog with a note, or shows why saving failed and keeps it open.
func connectSaved(s State, ev AgentEvent) State {
	if s.Connect == nil {
		return s
	}
	if ev.Text != "" {
		s.Log = append(slices.Clip(s.Log), Entry{Kind: EntryErr, Text: "could not save the provider: " + ev.Text})
		return s
	}
	c := *s.Connect
	id := c.Name + "/" + c.Model
	note := "Connected " + c.Name + ". /models to use " + id + "."
	i := slices.IndexFunc(ev.Models, func(m model.ModelChoice) bool { return m.ID == id })
	if i >= 0 && ev.Models[i].NoKey != "" {
		note += "\nSet the key, then reopen the terminal: " + keyHint(ev.Models[i].NoKey)
	}
	s.Connect, s.Models, s.Pop = nil, ev.Models, Popup{}
	s.Input = setInput(s.Input, "")
	s.Log = append(slices.Clip(s.Log), Entry{Kind: EntryNote, Text: note})
	s.NewBelow = s.NewBelow || !s.Follow
	return s
}

// connectPrompt is the question the dialog asks now.
func connectPrompt(c Connect) string {
	return "Connect a provider (" + strconv.Itoa(c.Step) + "/4): " + connectWhat(c) + " · Esc cancels"
}

// connectWhat is what the step asks for.
func connectWhat(c Connect) string {
	what := [...]string{
		"name, e.g. openrouter", "base URL, e.g. https://openrouter.ai/api/v1",
		"env var holding the key (empty: none)", "model",
	}[min(max(c.Step, 1), 4)-1]
	if c.Fetching {
		what += " — loading list…"
	}
	return what
}

func validName(s string) (string, string) {
	s = strings.ToLower(s)
	if !providerName.MatchString(s) {
		return "", "name: letters, digits, . _ - only"
	}
	return s, ""
}

func validURL(s string) (string, string) {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return "", "base URL must start with http:// or https://"
	}
	return strings.TrimRight(s, "/"), ""
}

// validKeyEnv accepts an env var name in UPPER_SNAKE case, or nothing. A key pasted here by mistake is mixed
// case or has a "-", so it is refused and never reaches config.json.
func validKeyEnv(s string) (bool, string) {
	keyLike := len(s) > 64 || len(s) >= 16 && !strings.Contains(s, "_") // AKIAIOSFODNN7EXAMPLE
	if s != "" && (!envName.MatchString(s) || keyLike) {
		return false, "enter the NAME of an environment variable, not the key itself"
	}
	return true, ""
}
