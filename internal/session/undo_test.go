package session

import (
	"clicoder/internal/model"
	"errors"
	"testing"
	"time"
)

func fileEv(path, content string) Event {
	fb := &model.FileBefore{Path: path, Content: []byte(content), Existed: true}
	return Event{Kind: KindFileBefore, At: at, File: fb}
}

func endEv(t time.Time) Event { return Event{Kind: KindTurnEnd, At: t, Turn: &TurnEnd{Status: "done"}} }

func linkEv(id string) Event { return Event{Kind: KindSubagent, At: at, Link: &Link{ID: id}} }

func noChild(string) ([]Event, error) { return nil, errors.New("no child") }

func paths(u Undo) []string {
	var out []string
	for _, f := range u.Files {
		out = append(out, f.Before.Path+"="+string(f.Before.Content))
	}
	return out
}

func TestPlanUndoLastTurn(t *testing.T) {
	end := at.Add(time.Minute)
	evs := []Event{
		userEv("u1"), fileEv("/x", "x0"), textEv("a1"), endEv(at),
		userEv("u2"), fileEv("/a", "v1"), fileEv("/a", "v2"), fileEv("/b", "b1"), textEv("a2"), endEv(end),
	}
	u, err := PlanUndo(evs, noChild)
	if err != nil || u.Turn != 2 || u.Text != "u2" || u.Shell {
		t.Fatalf("%+v %v", u, err)
	}
	if got := paths(u); len(got) != 2 || got[0] != "/a=v1" || got[1] != "/b=b1" {
		t.Fatal(got)
	}
	if !u.Files[0].Since.Equal(end) {
		t.Fatal(u.Files[0].Since)
	}
}

func TestPlanUndoSkipsRewound(t *testing.T) {
	later := at.Add(time.Hour)
	rw := rewindEv(2, "/a")
	rw.At = later
	evs := []Event{
		userEv("u1"), fileEv("/a", "a0"), fileEv("/c", "c0"), endEv(at),
		userEv("u2"), fileEv("/a", "a1"), endEv(at), rw,
	}
	u, err := PlanUndo(evs, noChild)
	if err != nil || u.Turn != 1 || u.Text != "u1" {
		t.Fatalf("%+v %v", u, err)
	}
	if !u.Files[0].Since.Equal(later) || !u.Files[1].Since.Equal(at) {
		t.Fatal(u.Files[0].Since, u.Files[1].Since)
	}
}

func TestPlanUndoNothing(t *testing.T) {
	for _, evs := range [][]Event{nil, {userEv("u1"), endEv(at), rewindEv(1)}} {
		if _, err := PlanUndo(evs, noChild); !errors.Is(err, ErrNothingToUndo) {
			t.Fatal(err)
		}
	}
}

func TestPlanUndoCompaction(t *testing.T) {
	comp := Event{Kind: KindCompaction, At: at, Msg: &model.Message{Role: model.RoleUser}}
	evs := []Event{userEv("u1"), endEv(at), comp, userEv("u2"), endEv(at)}
	if u, err := PlanUndo(evs, noChild); err != nil || u.Turn != 2 {
		t.Fatal("a compaction before the turn's message is fine", u, err)
	}
	evs = append(evs, comp)
	if _, err := PlanUndo(evs, noChild); !errors.Is(err, ErrPastCompaction) {
		t.Fatal(err)
	}
}

func shellUse() model.Block {
	return model.Block{Kind: model.BlockToolUse, ToolID: "s", ToolName: "shell"}
}

// shellRan is what the agent logs when a shell call is let through.
func shellRan() Event {
	return Event{Kind: KindFileBefore, At: at, File: &model.FileBefore{Shell: true}}
}

func TestPlanUndoShell(t *testing.T) {
	evs := []Event{userEv("u1"), assistantEv(shellUse()), endEv(at)}
	if u, _ := PlanUndo(evs, noChild); u.Shell {
		t.Fatal("a denied call ran nothing")
	}
	evs = []Event{userEv("u1"), assistantEv(shellUse()), shellRan(), endEv(at)}
	if u, _ := PlanUndo(evs, noChild); !u.Shell || len(u.Files) != 0 {
		t.Fatalf("%+v", u)
	}
	child := func(string) ([]Event, error) { return []Event{userEv("c"), assistantEv(shellUse()), shellRan()}, nil }
	evs = []Event{userEv("u1"), linkEv("k"), endEv(at)}
	if u, _ := PlanUndo(evs, child); !u.Shell {
		t.Fatal("its subagent ran a command")
	}
}

func TestPlanUndoSubagent(t *testing.T) {
	child := func(id string) ([]Event, error) {
		if id != "k" {
			t.Fatal(id)
		}
		return []Event{userEv("c"), fileEv("/a", "from-child"), fileEv("/b", "b-child")}, nil
	}
	evs := []Event{userEv("u1"), linkEv("k"), fileEv("/a", "later"), endEv(at)}
	u, err := PlanUndo(evs, child)
	if got := paths(u); err != nil || len(got) != 2 || got[0] != "/a=from-child" || got[1] != "/b=b-child" {
		t.Fatal(got, err)
	}
	u, err = PlanUndo(evs, noChild)
	if got := paths(u); err != nil || !u.Lost || len(got) != 1 || got[0] != "/a=later" {
		t.Fatal("a child that cannot be read is reported, the rest still undone", got, err)
	}
}

// A turn-end hook's message is a user event inside the turn, not a new turn.
func TestPlanUndoHookNudge(t *testing.T) {
	nudge := userEv("[turn-end hook] tests fail")
	evs := []Event{
		userEv("fix it"), fileEv("/a", "a0"), textEv("done"), nudge, fileEv("/b", "b0"), textEv("ok"),
		endEv(at),
	}
	u, err := PlanUndo(evs, noChild)
	if got := paths(u); err != nil || u.Turn != 1 || u.Text != "fix it" || len(got) != 2 {
		t.Fatalf("%+v %v", u, err)
	}
	evs = append(evs, rewindEv(1))
	if got := Derive(evs); len(got) != 0 {
		t.Fatal(texts(got))
	}
}

func TestLastInputSkipsRewound(t *testing.T) {
	big := textEv("big")
	big.Usage = &model.Usage{Input: 150000}
	small := textEv("small")
	small.Usage = &model.Usage{Input: 1000}
	evs := []Event{userEv("u1"), small, endEv(at), userEv("u2"), big, endEv(at), rewindEv(2)}
	if n := LastInput(evs); n != 1000 {
		t.Fatal(n)
	}
}
