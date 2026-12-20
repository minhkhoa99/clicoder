package tui

import (
	"clicoder/internal/model"
	"testing"
	"time"
)

func TestShiftTabCyclesModes(t *testing.T) {
	s := st()
	s.Mode = model.PermAsk
	for _, want := range []model.PermMode{model.PermAutoEdit, model.PermPlan, model.PermAsk} {
		if s, _ = press(s, KeyTab, ModShift); s.Mode != want {
			t.Fatal(s.Mode, want)
		}
	}
	s.BypassOK = true
	for _, want := range []model.PermMode{model.PermAutoEdit, model.PermPlan, model.PermBypass, model.PermAsk} {
		if s, _ = press(s, KeyTab, ModShift); s.Mode != want {
			t.Fatal("with --yes", s.Mode, want)
		}
	}
}

func TestTabNoLongerSwitches(t *testing.T) {
	s := st()
	if s2, _ := press(s, KeyTab, 0); s2.Agent != "Build" || s2.Mode != s.Mode || s2.Input.Text() != "" {
		t.Fatalf("%+v", s2)
	}
}

func TestModeLabel(t *testing.T) {
	cases := []struct {
		mode  model.PermMode
		label string
		fg    Color
	}{
		{model.PermAsk, "ask", colGray},
		{model.PermAutoEdit, "auto-edit", colPurple},
		{model.PermPlan, "plan", colOrange},
		{model.PermBypass, "bypass", colRed},
	}
	for _, c := range cases {
		s := st()
		s.Mode = c.mode
		f := View(s, t0)
		y := rowOf(f, "Build  claude")
		x := colOf(f, y, c.label)
		if x < 0 || cell(f, x, y).St.FG != c.fg || cell(f, x+strWidth(c.label), y).Ch != " " {
			t.Fatalf("%v: label %q in %v\n%s", c.mode, c.label, c.fg, f)
		}
		if bar := cell(f, colOf(f, y, "Build")-2, y); bar.Ch != "┃" {
			t.Fatal(bar)
		}
	}
}

func TestBypassColorsTheBox(t *testing.T) {
	s := st()
	s.Mode = model.PermBypass
	f := View(s, t0)
	y := rowOf(f, "Build  claude")
	if cell(f, colOf(f, y, "Build")-2, y).St.FG != colRed {
		t.Fatalf("bypass is red\n%s", f)
	}
}

func TestHelpShowsModes(t *testing.T) {
	s, _ := enter(st(), "/help")
	f := View(s, t0)
	if rowOf(f, "shift+tab") < 0 || rowOf(f, "ask → auto-edit → plan") < 0 {
		t.Fatalf("\n%s", f)
	}
}

func TestStartMode(t *testing.T) {
	for _, yes := range []bool{false, true} {
		c := &fakeConsole{w: 80, h: 24}
		l := &loop{c: c, clock: func() time.Time { return t0 }}
		s, err := l.start(Options{Yes: yes})
		must(t, err)
		want := model.PermAsk
		if yes {
			want = model.PermBypass
		}
		if s.Mode != want || s.BypassOK != yes {
			t.Fatal(yes, s.Mode, s.BypassOK)
		}
	}
}
