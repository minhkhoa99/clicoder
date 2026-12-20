package harness

// Effective returns the text files the layers resolve to, keyed by their path in a layer:
// system.md, guardrails.md, tools.md, lessons.md and skills/<name>.md. `clicoder evolve`
// shows them to the model it asks for edits.
func Effective(home, root string) (map[string]string, error) {
	ls := stack(home, root)
	files := map[string]string{}
	for _, name := range append(order, "lessons.md") {
		s, err := lastFile(ls, name)
		if err != nil {
			return nil, err
		}
		files[name] = s
	}
	skills, _, err := loadSkills(ls)
	if err != nil {
		return nil, err
	}
	for name, body := range skills {
		files["skills/"+name+".md"] = body
	}
	return files, nil
}
