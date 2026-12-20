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
	case "new":
		s.Status = Status{} // phase 2 has no session: a new one is an empty screen and status
		s.Msgs = nil
	case "clear":
		s.Msgs = nil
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
	s.Msgs = append(slices.Clip(s.Msgs), prompt)
	sent := setInput(s.Input, typed).Sent()
	s.Input.Hist, s.Input.HistPos = sent.Hist, len(sent.Hist) // a palette pick keeps the draft
	return s, Effect{Submit: prompt, Typed: typed}
}

// agentsPopup lists Build and Plan with the current agent selected.
func agentsPopup(agent string) Popup {
	p := Popup{Kind: PopAgents, Items: []Item{
		{Name: "Build", Desc: "edit files and run commands", Kind: ItemAgent},
		{Name: "Plan", Desc: "read-only: explore and plan", Kind: ItemAgent},
	}}
	if agent == "Plan" {
		p.Sel = 1
	}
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
