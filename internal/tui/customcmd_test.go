package tui

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestParseCommand(t *testing.T) {
	want := Item{Name: "review", Desc: "Review the diff", Prompt: "Review $ARGUMENTS.", Kind: ItemCustom}
	md := "---\ndescription: Review the diff\nmodel: x\n---\nReview $ARGUMENTS."
	if got := parseCommand("review", md); got != want {
		t.Fatalf("%+v", got)
	}
	crlf := "---\r\ndescription: Review the diff\r\n---\r\nReview $ARGUMENTS.\r\n"
	if got := parseCommand("review", crlf); got != want {
		t.Fatalf("crlf: %+v", got)
	}
	if got := parseCommand("x", "just do it"); got.Desc != "" || got.Prompt != "just do it" {
		t.Fatalf("no frontmatter: %+v", got)
	}
}

func TestExpandArgs(t *testing.T) {
	cases := [][3]string{
		{"Review $ARGUMENTS.", "parser", "Review parser."},
		{"Run the tests.", "fast", "Run the tests.\n\nfast"},
		{"Review $ARGUMENTS.", "", "Review ."},
		{"Run the tests.", "", "Run the tests."},
	}
	for _, c := range cases {
		if got := expandArgs(c[0], c[1]); got != c[2] {
			t.Errorf("%q: %q", c, got)
		}
	}
}

func writeCmd(t *testing.T, root, name, body string) {
	t.Helper()
	dir := filepath.Join(root, ".clicoder", "commands")
	must(t, os.MkdirAll(dir, 0o755))
	must(t, os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644))
}

func TestLoadCommands(t *testing.T) {
	proj, home := t.TempDir(), t.TempDir()
	writeCmd(t, proj, "review.md", "project review")
	writeCmd(t, home, "review.md", "global review")
	writeCmd(t, home, "deploy.md", "deploy it")
	writeCmd(t, home, "Bad Name.md", "x")
	writeCmd(t, home, "notes.txt", "x")
	writeCmd(t, filepath.Join(home, ".clicoder", "commands", "sub"), "deep.md", "x")
	must(t, os.MkdirAll(filepath.Join(home, ".clicoder", "commands", "dir.md"), 0o755))
	got := loadCommands(proj, home)
	if !slices.Equal(names(got), []string{"deploy", "review"}) || got[1].Prompt != "project review" {
		t.Fatalf("%+v", got)
	}
}

func TestLoadCommandsEdgeCases(t *testing.T) {
	if got := loadCommands(t.TempDir(), ""); got != nil {
		t.Fatal("missing folders:", got)
	}
	home := t.TempDir()
	writeCmd(t, home, "empty.md", "")
	writeCmd(t, home, "fm.md", "---\ndescription: only\n---\n")
	writeCmd(t, home, "open.md", "---\ndescription: never closed\nbody")
	got := loadCommands("", home)
	if len(got) != 3 || got[0].Prompt != "" || got[1].Desc != "only" || got[1].Prompt != "" {
		t.Fatalf("%+v", got)
	}
	if got[2].Prompt != "---\ndescription: never closed\nbody" {
		t.Fatalf("unclosed frontmatter is body: %+v", got[2])
	}
}

func TestMergeCommands(t *testing.T) {
	custom := []Item{{Name: "zed", Kind: ItemCustom}, {Name: "help", Kind: ItemCustom}, {Name: "abc", Kind: ItemCustom}}
	got, notes := mergeCommands(builtinCommands(), custom)
	if len(got) != 14 || got[12].Name != "abc" || got[13].Name != "zed" || got[0].Kind != ItemBuiltin {
		t.Fatalf("%v", names(got))
	}
	if !slices.Equal(notes, []string{"custom command /help is shadowed by the built-in"}) {
		t.Fatal(notes)
	}
}
