package tui

import (
	"slices"
	"testing"
)

func TestEditorCmdUnquotedSpaces(t *testing.T) {
	exists := func(p string) bool { return p == `C:\Users\Minh Khoa\ed.cmd` || p == `C:\Program Files\Ed\ed.exe` }
	cases := []struct {
		v    string
		want []string
	}{
		{`C:\Users\Minh Khoa\ed.cmd`, []string{`C:\Users\Minh Khoa\ed.cmd`}},
		{`C:\Program Files\Ed\ed.exe -n --wait`, []string{`C:\Program Files\Ed\ed.exe`, "-n", "--wait"}},
		{"code -w", []string{"code", "-w"}},
	}
	for _, c := range cases {
		env := func(k string) string { return map[string]string{"EDITOR": c.v}[k] }
		if got := editorCmd(env, "windows", exists); !slices.Equal(got, c.want) {
			t.Errorf("%q: %q", c.v, got)
		}
	}
}

func TestPaletteTopFixed(t *testing.T) {
	s, _ := Update(chatWith(""), Event{Key: KeyRune, Rune: 'p', Mod: ModCtrl}, t0)
	all := rowOf(View(s, t0), ">")
	s, _ = typeIn(s, "ex")
	if one := rowOf(View(s, t0), "> ex"); one != all {
		t.Fatalf("the palette must not move while filtering: %d -> %d", all, one)
	}
}

func TestDialogBackdrop(t *testing.T) {
	s, _ := Update(st(), Event{Key: KeyRune, Rune: 'p', Mod: ModCtrl}, t0)
	f := View(s, t0)
	if c := cell(f, 1, f.H-1); c.Ch != "~" || c.St.FG != colBackdrop {
		t.Fatalf("the screen behind the palette is dimmed: %+v", c)
	}
	s.Pop, s.Help = Popup{}, true
	f = View(s, t0)
	if c := cell(f, 1, f.H-1); c.Ch != "~" || c.St.FG != colBackdrop {
		t.Fatalf("help dims the screen too: %+v", c)
	}
}
