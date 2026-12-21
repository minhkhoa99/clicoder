package tui

import (
	"slices"
	"strconv"
	"strings"
)

// runCommand runs a picked or typed command with its arguments; built-ins ignore the arguments.
func runCommand(s State, it Item, args string) (State, Effect) {
	if it.Kind == ItemCustom {
		return runCustom(s, it, args)
	}
	if it.Phase > 0 {
		s.Notice = "/" + it.Name + " is not available yet (phase " + strconv.Itoa(it.Phase) + ")"
		return s, Effect{}
	}
	switch it.Name {
	case "help":
		s.Help = true
	case "agents":
		s.Pop = agentsPopup(s.Agent)
	case "models":
		return modelsPopup(s), Effect{}
	case "connect":
		return startConnect(s), Effect{}
	case "new":
		s.Status, s.Log = Status{}, nil
		return s, Effect{Reset: s.HasAI}
	case "compact", "init", "undo":
		return aiCommand(s, it.Name)
	case "clear":
		s.Log = nil
	case "editor":
		return s, Effect{Editor: true}
	case "exit":
		return s, Effect{Quit: true}
	}
	return s, Effect{}
}

// runCustom sends a custom command's prompt with args in place of $ARGUMENTS; the history keeps
// the command as typed.
func runCustom(s State, it Item, args string) (State, Effect) {
	prompt := expandArgs(it.Prompt, args)
	if strings.TrimSpace(prompt) == "" {
		s.Notice = "/" + it.Name + " has an empty prompt"
		return s, Effect{}
	}
	typed := strings.TrimSpace("/" + it.Name + " " + args)
	s.Log = append(slices.Clip(s.Log), Entry{Kind: EntryUser, Text: prompt, Mode: s.Mode, Typed: typed})
	sent := setInput(s.Input, typed).Sent()
	s.Input.Hist, s.Input.HistPos = sent.Hist, len(sent.Hist) // a palette pick keeps the draft
	s.Busy, s.Follow, s.NewBelow = s.HasAI, true, false
	return s, Effect{Submit: prompt, Typed: typed, Turn: turnText(s, prompt)}
}

// aiCommand runs /compact or /init on the Backend; without one they wait for phase 3.
func aiCommand(s State, name string) (State, Effect) {
	if !s.HasAI {
		s.Notice = "/" + name + " is not available yet (phase 3)"
		return s, Effect{}
	}
	s.Busy, s.Follow, s.NewBelow = true, true, false
	switch name {
	case "compact":
		return s, Effect{Compact: true}
	case "undo":
		return s, Effect{Undo: true}
	}
	s.Log = append(slices.Clip(s.Log), Entry{Kind: EntryUser, Text: "/init", Mode: s.Mode})
	return s, Effect{Submit: initPrompt, Typed: "/init", Turn: initPrompt}
}

// turnText is text when a Backend will run it, else "".
func turnText(s State, text string) string {
	if s.HasAI {
		return text
	}
	return ""
}

// agentsPopup lists the agents with the current one selected. Plan is a mode now (shift+tab).
func agentsPopup(agent string) Popup {
	p := Popup{Kind: PopAgents, Items: []Item{{Name: "Build", Desc: "the coding agent", Kind: ItemAgent}}}
	p.Sel = max(slices.IndexFunc(p.Items, func(it Item) bool { return it.Name == agent }), 0)
	return p
}

// slashCommand splits "/word rest" into a command and its arguments when word names one. A word with
// no "/" that names none is an unknown command; anything else is an ordinary message.
func slashCommand(text string, cmds []Item) (it Item, args string, unknown bool) {
	rest, ok := strings.CutPrefix(text, "/")
	word, args := rest, ""
	if i := strings.IndexFunc(rest, isBlank); i >= 0 {
		word, args = rest[:i], rest[i+1:]
	}
	if !ok || word == "" {
		return Item{}, "", false
	}
	if i := slices.IndexFunc(cmds, func(c Item) bool { return c.Name == word }); i >= 0 {
		return cmds[i], strings.TrimSpace(args), false
	}
	return Item{}, "", !strings.Contains(word, "/")
}
