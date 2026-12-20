package tui

import (
	"strings"
	"time"
)

// chat draws the conversation: messages above, the input box pinned to the bottom, the status line last.
func chat(f *Frame, s State, now time.Time) {
	bw := s.W - 2
	statusY := s.H - 1
	rows := inputRows(s, bw)
	boxY := statusY - rows - 2
	drawMessages(f, s, boxY-1)
	drawInput(f, s, boxSpec{rect: rect{1, boxY, bw}, Rows: rows})
	statusW := s.W - 2
	if hint := statusHint(s, now); hint != "" {
		statusW -= strWidth(hint) + 1
		f.Right(s.W-1, statusY, hint, on(colGray))
	}
	f.Text(1, statusY, clip(statusText(s.Status), statusW), on(colGray))
	switch {
	case s.Ask != nil:
		f.Text(1, boxY-1, ellipsis("Allow "+strings.TrimSpace(s.Ask.Tool+" "+s.Ask.Arg)+"? y/n", bw), on(colOrange))
	case noticeShown(s, now):
		f.Text(1, boxY-1, ellipsis(s.Notice, bw), on(colGray))
	case s.Connect != nil:
		f.Text(1, boxY-1, ellipsis(connectPrompt(*s.Connect), bw), on(colOrange))
	case s.NewBelow && !s.Follow:
		f.Right(s.W-1, boxY-1, "↓ new", on(colGray))
	}
	drawPopups(f, s, rect{1, boxY, bw}, boxY)
}

// statusHint is the status line's right side: how to stop a running turn, or the armed quit.
func statusHint(s State, now time.Time) string {
	switch {
	case s.Busy:
		return "esc interrupt"
	case now.Before(s.QuitAt):
		return quitHint
	}
	return ""
}
