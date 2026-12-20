package tui

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestEditorCmd(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	cases := []struct {
		env  map[string]string
		goos string
		want []string
	}{
		{map[string]string{"VISUAL": "code -w", "EDITOR": "vim"}, "linux", []string{"code", "-w"}},
		{map[string]string{"EDITOR": "vim"}, "linux", []string{"vim"}},
		{nil, "windows", []string{"notepad"}},
		{nil, "linux", []string{"vi"}},
		{
			map[string]string{"EDITOR": `"C:\Program Files\Ed\ed.exe" -n`},
			"windows",
			[]string{`C:\Program Files\Ed\ed.exe`, "-n"},
		},
	}
	for _, c := range cases {
		if got := editorCmd(env(c.env), c.goos, func(string) bool { return false }); !slices.Equal(got, c.want) {
			t.Errorf("%v: %q", c.env, got)
		}
	}
}

// TestHelperEditor is the fake editor TestEditTextRoundTrip runs: it upper-cases the file it is given.
func TestHelperEditor(t *testing.T) {
	if os.Getenv("CLICODER_HELPER_EDITOR") != "1" {
		return
	}
	p := os.Args[len(os.Args)-1]
	b, err := os.ReadFile(p)
	if err == nil && strings.HasSuffix(p, ".md") {
		err = os.WriteFile(p, []byte(strings.ToUpper(string(b))+"\r\n"), 0o600)
	}
	if err != nil {
		os.Exit(2)
	}
	os.Exit(0)
}

func TestEditTextRoundTrip(t *testing.T) {
	t.Setenv("CLICODER_HELPER_EDITOR", "1")
	got, err := editText(context.Background(), []string{os.Args[0], "-test.run=^TestHelperEditor$"}, "hi\nthere")
	if err != nil || got != "HI\nTHERE" {
		t.Fatalf("%q %v", got, err)
	}
	if _, err := editText(context.Background(), []string{"clicoder-no-such-editor"}, "x"); err == nil {
		t.Fatal("a missing editor is an error")
	}
}
