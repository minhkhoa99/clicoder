package hook

import "context"

// eventNames are the names hooks.json and payloads use, indexed by Name.
var eventNames = [...]string{"pre-step", "pre-request", "pre-tool", "post-tool", "turn-end"}

// Event is the event's name as written in hooks.json.
func (n Name) Event() string { return eventNames[n] }

// ParseName maps a hooks.json event name to its Name.
func ParseName(s string) (Name, bool) {
	for i, e := range eventNames {
		if e == s {
			return Name(i), true
		}
	}
	return 0, false
}

// On adds h after the handlers already registered for n.
func (b *Bus) On(n Name, h Handler) {
	if b.handlers == nil {
		b.handlers = map[Name][]Handler{}
	}
	b.handlers[n] = append(b.handlers[n], h)
}

// Fire runs n's handlers in order and stops at the first block. A replaced Input is
// passed to the handlers after it and returned. A nil Bus fires nothing.
func (b *Bus) Fire(ctx context.Context, n Name, p Payload) Result {
	var res Result
	if b == nil {
		return res
	}
	for _, h := range b.handlers[n] {
		r := h(ctx, p)
		if r.Input != nil {
			p.Input, res.Input = r.Input, r.Input
		}
		if r.Block {
			res.Block, res.Reason = true, r.Reason
			return res
		}
	}
	return res
}
