package session

// turnStarts marks the user events that start a turn: the first after the log's start or a turn's end. A
// turn-end hook's message is a user event inside the turn that goes on.
func turnStarts(evs []Event) []bool {
	out := make([]bool, len(evs))
	open := false
	for i, e := range evs {
		switch e.Kind {
		case KindStart, KindTurnEnd:
			open = false
		case KindUser:
			out[i], open = !open, true
		}
	}
	return out
}

// inRewound marks the events of rewound turns. Turn N is the N-th turn of the log, counting rewound ones, from
// its first user event up to the next turn's; rewinds add up.
func inRewound(evs []Event) []bool {
	drop := map[int]bool{}
	for _, e := range evs {
		if e.Kind == KindRewind && e.Rewind != nil {
			drop[e.Rewind.Turn] = true
		}
	}
	out := make([]bool, len(evs))
	if len(drop) == 0 {
		return out
	}
	turn, starts := 0, turnStarts(evs)
	for i := range evs {
		if starts[i] {
			turn++
		}
		out[i] = drop[turn]
	}
	return out
}
