package tui

import (
	"clicoder/internal/model"
	"runtime"
	"slices"
)

// dialog reports whether p is drawn as a centered dialog with a query line: the palette or /models.
func (p Popup) dialog() bool { return p.Kind == PopPalette || p.Kind == PopModels }

// modelsPopup opens /models on the current model; not while a turn runs, which the switch would end.
func modelsPopup(s State) State {
	if s.Busy {
		s.Notice = busyNotice
		return s
	}
	items := modelItems(s)
	sel := max(slices.IndexFunc(items, func(it Item) bool { return it.Name == s.Model }), 0)
	s.Pop = Popup{Kind: PopModels, Items: items, Sel: sel, All: items}
	return s
}

// modelItems is what /models lists: the recent models first, then the rest in the order given. The current
// model is listed even when no provider offers it (a --model id).
func modelItems(s State) []Item {
	known := make(map[string]model.ModelChoice, len(s.Models))
	for _, c := range s.Models {
		known[c.ID] = c
	}
	ids := make([]string, 0, len(s.Recent)+len(s.Models)+1)
	if _, ok := known[s.Model]; !ok && s.Model != "" {
		ids = append(ids, s.Model)
	}
	for _, id := range s.Recent {
		if _, ok := known[id]; ok {
			ids = append(ids, id)
		}
	}
	for _, c := range s.Models {
		ids = append(ids, c.ID)
	}
	items := make([]Item, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		items = append(items, modelItem(id, known, s.Provider))
	}
	return items
}

// modelItem is id's row: its provider, or why it cannot be used yet.
func modelItem(id string, known map[string]model.ModelChoice, provider string) Item {
	c, ok := known[id]
	switch {
	case !ok:
		return Item{Name: id, Desc: provider, Kind: ItemModel}
	case c.NoKey != "":
		return Item{Name: id, Desc: "(no key: " + c.NoKey + ")", Kind: ItemNoKey}
	}
	return Item{Name: id, Desc: c.Provider, Kind: ItemModel}
}

// pickModel switches to the model it names. A conversation keeps its model, so with one this starts a new
// session; an empty session switches in place.
func pickModel(s State, it Item) (State, Effect) {
	i := slices.IndexFunc(s.Models, func(c model.ModelChoice) bool { return c.ID == it.Name })
	switch {
	case s.Busy:
		s.Notice = busyNotice
		return s, Effect{}
	case it.Kind == ItemNoKey && i >= 0:
		k := s.Models[i].NoKey
		s.Notice = "set " + k + " first (" + keyHint(k) + ")"
		return s, Effect{}
	case it.Name == s.Model:
		return s, Effect{}
	}
	was := [2]string{s.Model, s.Provider}
	s.Model, s.Provider = it.Name, it.Desc
	s.Recent = model.PushRecent(s.Recent, it.Name)
	if len(s.Log) > 0 {
		s.Log, s.Status = nil, Status{}
		s.Notice = "new session with " + it.Name
	}
	return s, Effect{Use: it.Name, Was: was}
}

// keyHint is the command that puts a key in the env var name, for this platform's shell.
func keyHint(name string) string {
	if runtime.GOOS == "windows" {
		return `setx ` + name + ` "<key>"`
	}
	return "export " + name + "=<key>"
}
