package tui

import "time"

// chat draws the conversation: messages above, the input box pinned to the bottom, the status line last.
func chat(f *Frame, s State, now time.Time) {
	bw := s.W - 2
	statusY := s.H - 1
	rows := inputRows(s, bw)
	boxY := statusY - rows - 2
	drawMessages(f, s, boxY-1)
	drawInput(f, s, boxSpec{rect: rect{1, boxY, bw}, Rows: rows})
	statusW := s.W - 2
	if now.Before(s.QuitAt) {
		statusW -= strWidth(quitHint) + 1
		f.Right(s.W-1, statusY, quitHint, on(colGray))
	}
	f.Text(1, statusY, clip(statusText(s.Status), statusW), on(colGray))
	if noticeShown(s, now) {
		f.Text(1, boxY-1, ellipsis(s.Notice, bw), on(colGray))
	}
	drawPopups(f, s, rect{1, boxY, bw}, boxY)
}

// drawMessages draws the sent messages into rows [0, areaH), bottom-anchored, oldest clipped.
func drawMessages(f *Frame, s State, areaH int) {
	var rows []string
	var bar []bool
	for i, e := range s.Log {
		m := e.Text
		if i > 0 {
			rows, bar = append(rows, ""), append(bar, false)
		}
		for _, l := range wrapWords(m, s.W-4) {
			rows, bar = append(rows, l), append(bar, true)
		}
	}
	start := max(0, len(rows)-areaH)
	y := areaH - (len(rows) - start)
	for i := start; i < len(rows); i, y = i+1, y+1 {
		if bar[i] {
			f.Text(1, y, "┃", on(colBlue))
			f.Text(3, y, rows[i], on(colWhite))
		}
	}
}
