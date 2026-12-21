package tui

// helpKeys are the shortcuts /help lists (spec §6.3), key then what it does.
var helpKeys = [][2]string{
	{"enter", "send (popup open: pick)"},
	{"shift+enter", "new line; also ctrl+j, or \\ before enter"},
	{"shift+tab", "mode: ask → auto-edit → plan (bypass with --yes)"},
	{"ctrl+p", "commands"},
	{"ctrl+o", "open the last tool call; again: all"},
	{"@", "pick a file"},
	{"!", "shell command, sent with the next message"},
	{"mouse", "wheel: scroll, click: open, shift+drag: copy"},
	{"esc", "close a popup or dialog"},
	{"ctrl+c", "clear input; twice on empty input: exit"},
	{"↑ / ↓", "sent messages; move between lines"},
	{"ctrl+w ctrl+u ctrl+k", "delete word, to line start, to line end"},
}

// drawHelp draws the /help dialog: a centered box with the keys and the commands, rows that do
// not fit are cut.
func drawHelp(f *Frame, s State) {
	f.CX = -1
	w := min(72, s.W-4)
	names := cmdRows(s.Commands, w-4)
	h := min(len(helpKeys)+len(names)+5, s.H-2)
	if w < 10 || h < 1 {
		return
	}
	x, y := (s.W-w)/2, (s.H-h)/2
	for i := range h {
		f.Fill(x, y+i, w, box(0))
	}
	rows := make([][2]string, 0, h)
	rows = append(rows, [2]string{"Keys", ""})
	rows = append(rows, helpKeys...)
	rows = append(rows, [2]string{}, [2]string{"Commands", ""})
	for _, n := range names {
		rows = append(rows, [2]string{"", n})
	}
	keyW := min(22, w/2)
	for i, r := range rows[:min(len(rows), h-1)] {
		if r[0] == "" {
			f.Text(x+2, y+i, ellipsis(r[1], w-4), box(colGray))
			continue
		}
		f.Text(x+2, y+i, ellipsis(r[0], keyW-1), Style{FG: colWhite, BG: colInputBG, Bold: r[1] == ""})
		f.Text(x+2+keyW, y+i, ellipsis(r[1], w-keyW-3), box(colGray))
	}
	f.Right(x+w-1, y+h-1, "esc close", box(colGray))
}

// cmdRows lays the command names "/name" out in rows of at most w columns.
func cmdRows(cmds []Item, w int) []string {
	var rows []string
	cur := ""
	for _, c := range cmds {
		n := "/" + c.Name
		if cur != "" && strWidth(cur)+2+strWidth(n) > w {
			rows, cur = append(rows, cur), ""
		}
		if cur != "" {
			cur += "  "
		}
		cur += n
	}
	if cur != "" {
		rows = append(rows, cur)
	}
	return rows
}
