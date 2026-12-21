package session

// inRewound marks the events of rewound turns. Turn N is the N-th user event of the log, counting rewound
// ones, up to the next user event; rewinds add up.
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
	turn := 0
	for i, e := range evs {
		if e.Kind == KindUser {
			turn++
		}
		out[i] = drop[turn]
	}
	return out
}
