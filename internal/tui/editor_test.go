package tui

import "testing"

func key(k Key, m Mod) Event { return Event{Key: k, Mod: m} }

func typeText(e Editor, s string) Editor {
	for _, r := range s {
		if r == '\n' {
			e, _ = e.Apply(key(KeyEnter, ModShift))
			continue
		}
		e, _ = e.Apply(Event{Key: KeyRune, Rune: r})
	}
	return e
}

func TestEditorEnterSubmits(t *testing.T) {
	e, act := typeText(Editor{}, "hi").Apply(key(KeyEnter, 0))
	if act != ActSubmit || e.Text() != "hi" {
		t.Fatal(act, e.Text())
	}
	if _, act := (Editor{}).Apply(key(KeyEnter, 0)); act != ActNone {
		t.Fatal("blank input submitted")
	}
	if _, act := typeText(Editor{}, "  \n ").Apply(key(KeyEnter, 0)); act != ActNone {
		t.Fatal("whitespace submitted")
	}
}

func TestEditorNewlines(t *testing.T) {
	evs := []Event{key(KeyEnter, ModShift), {Key: KeyRune, Rune: 'j', Mod: ModCtrl}, {Key: KeyPaste, Text: "\n"}}
	for _, ev := range evs {
		e, act := typeText(Editor{}, "a").Apply(ev)
		if act != ActNone || e.Text() != "a\n" {
			t.Errorf("%+v: %q", ev, e.Text())
		}
	}
	e, act := typeText(Editor{}, `a\`).Apply(key(KeyEnter, 0))
	if act != ActNone || e.Text() != "a\n" {
		t.Fatalf("backslash-enter: %q", e.Text())
	}
}

func TestEditorPasteCRLF(t *testing.T) {
	e, _ := (Editor{}).Apply(Event{Key: KeyPaste, Text: "a\r\nb"})
	if e.Text() != "a\nb" || e.Cur != 3 {
		t.Fatal(e.Text(), e.Cur)
	}
}

func TestEditorCombiningMarks(t *testing.T) {
	e := typeText(Editor{}, "xe\u0302\u0301") // x + ế decomposed
	e, _ = e.Apply(key(KeyLeft, 0))
	if e.Cur != 1 {
		t.Fatal(e.Cur)
	}
	e, _ = e.Apply(key(KeyDelete, 0))
	if e.Text() != "x" {
		t.Fatalf("%q", e.Text())
	}
	e = typeText(Editor{}, "e\u0302\u0301")
	e, _ = e.Apply(key(KeyBackspace, 0))
	if e.Text() != "" {
		t.Fatalf("%q", e.Text())
	}
}

func TestEditorWordKeys(t *testing.T) {
	e := typeText(Editor{}, "foo bar baz")
	e, _ = e.Apply(Event{Key: KeyRune, Rune: 'w', Mod: ModCtrl})
	if e.Text() != "foo bar " {
		t.Fatalf("ctrl+w: %q", e.Text())
	}
	e, _ = e.Apply(key(KeyLeft, ModCtrl))
	if e.Cur != 4 {
		t.Fatal("ctrl+left", e.Cur)
	}
	e, _ = e.Apply(Event{Key: KeyRune, Rune: 'k', Mod: ModCtrl})
	if e.Text() != "foo " {
		t.Fatalf("ctrl+k: %q", e.Text())
	}
	e, _ = e.Apply(Event{Key: KeyRune, Rune: 'u', Mod: ModCtrl})
	if e.Text() != "" {
		t.Fatalf("ctrl+u: %q", e.Text())
	}
}

func TestEditorHomeEndRight(t *testing.T) {
	e := typeText(Editor{}, "ab\ncd")
	e, _ = e.Apply(key(KeyHome, 0))
	if e.Cur != 3 {
		t.Fatal("home", e.Cur)
	}
	e, _ = e.Apply(key(KeyRight, ModCtrl))
	e, _ = e.Apply(key(KeyEnd, 0))
	if e.Cur != 5 {
		t.Fatal("end", e.Cur)
	}
}

func TestEditorHistory(t *testing.T) {
	e := Editor{Hist: []string{"one", "two"}, HistPos: 2}
	e = typeText(e, "dr")
	e, _ = e.Apply(key(KeyUp, 0))
	if e.Text() != "two" {
		t.Fatal(e.Text())
	}
	e, _ = e.Apply(key(KeyUp, 0))
	if e.Text() != "one" {
		t.Fatal(e.Text())
	}
	e, _ = e.Apply(key(KeyUp, 0))
	if e.Text() != "one" {
		t.Fatal("past oldest", e.Text())
	}
	e, _ = e.Apply(key(KeyDown, 0))
	e, _ = e.Apply(key(KeyDown, 0))
	if e.Text() != "dr" {
		t.Fatalf("draft not restored: %q", e.Text())
	}
}

func TestEditorUpMovesInsideMultiline(t *testing.T) {
	e := Editor{Hist: []string{"old"}, HistPos: 1}
	e = typeText(e, "ab\nc")
	e, _ = e.Apply(key(KeyUp, 0))
	if e.Text() != "ab\nc" || e.Cur != 1 {
		t.Fatal("up on row 2 must move to row 1 col 1", e.Cur)
	}
}

func TestEditorSent(t *testing.T) {
	e := typeText(Editor{Hist: []string{"x"}, HistPos: 1}, "x").Sent()
	if e.Text() != "" || len(e.Hist) != 1 || e.HistPos != 1 {
		t.Fatal(e)
	}
	e = typeText(e, "y").Sent()
	if len(e.Hist) != 2 || e.Hist[1] != "y" || e.HistPos != 2 {
		t.Fatal(e)
	}
}

func TestEditorIgnoresOtherKeys(t *testing.T) {
	e := typeText(Editor{}, "a")
	for _, ev := range []Event{key(KeyTab, 0), key(KeyEsc, 0), key(KeyPgUp, 0), {Key: KeyRune, Rune: 'x', Mod: ModAlt}} {
		if got, act := e.Apply(ev); got.Text() != "a" || act != ActNone {
			t.Errorf("%+v changed input: %q", ev, got.Text())
		}
	}
}

func TestEditorAltWordKeys(t *testing.T) {
	e := typeText(Editor{}, "foo bar")
	if e, _ = e.Apply(Event{Key: KeyBackspace, Mod: ModAlt}); e.Text() != "foo " {
		t.Fatal(e.Text())
	}
	e = typeText(Editor{}, "foo bar")
	e, _ = e.Apply(Event{Key: KeyRune, Rune: 'b', Mod: ModAlt})
	if e.Cur != 4 {
		t.Fatal("alt+b", e.Cur)
	}
	e, _ = e.Apply(Event{Key: KeyLeft, Mod: ModAlt})
	if e, _ = e.Apply(Event{Key: KeyRune, Rune: 'f', Mod: ModAlt}); e.Cur != 3 {
		t.Fatal("alt+left then alt+f", e.Cur)
	}
}

func TestEditorVerticalKeepsDisplayColumn(t *testing.T) {
	e := Editor{Buf: []rune("中文\nabcde"), Cur: 2}
	if e, _ = e.Apply(key(KeyDown, 0)); e.Cur != 7 {
		t.Fatal("wide line down", e.Cur)
	}
	e = Editor{Buf: []rune("ab\ne\u0301x"), Cur: 1}
	if e, _ = e.Apply(key(KeyDown, 0)); e.Cur != 5 {
		t.Fatal("landed inside a cluster", e.Cur)
	}
}

func TestEditorHistoryKeepsEdits(t *testing.T) {
	e := Editor{Hist: []string{"a", "b"}, HistPos: 2}
	e, _ = e.Apply(key(KeyUp, 0))
	e = typeText(e, "X")
	e, _ = e.Apply(key(KeyUp, 0))
	if e, _ = e.Apply(key(KeyDown, 0)); e.Text() != "bX" {
		t.Fatal("edit lost:", e.Text())
	}
	e = e.Sent()
	if e, _ = e.Apply(key(KeyUp, 0)); e.Text() != "bX" {
		t.Fatal(e.Text())
	}
	if e, _ = e.Apply(key(KeyUp, 0)); e.Text() != "b" {
		t.Fatal("history entry changed:", e.Text())
	}
}
