package tool

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestEditRefusesGitDir(t *testing.T) {
	root := t.TempDir()
	write(t, root, ".git/config", "[core]\n")
	for _, in := range []string{
		`{"path":".git/config","old":"[core]","new":"[core]\n\tfsmonitor = calc"}`,
		`{"path":".GIT/hooks/pre-commit","old":"","new":"calc"}`,
		`{"path":"sub/.git/x","old":"","new":"x"}`,
	} {
		if _, err := (Edit{Root: root}).Run(t.Context(), []byte(in)); !errors.Is(err, ErrProtected) {
			t.Errorf("%s: err = %v, want ErrProtected", in, err)
		}
	}
}

// Files checked out with core.autocrlf are CRLF, but read shows lines without \r.
func TestEditCRLFFileWithLFText(t *testing.T) {
	root := t.TempDir()
	p := write(t, root, "a.go", "func a() {\r\n\treturn 1\r\n}\r\n")
	in := `{"path":"a.go","old":"func a() {\n\treturn 1","new":"func a() {\n\tx := 1\n\treturn x"}`
	if _, err := (Edit{Root: root}).Run(t.Context(), []byte(in)); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(p)
	if want := "func a() {\r\n\tx := 1\r\n\treturn x\r\n}\r\n"; string(got) != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestEditCRLFSingleLineKeepsEndings(t *testing.T) {
	root := t.TempDir()
	p := write(t, root, "a.go", "a\r\n\treturn 1\r\n")
	in := `{"path":"a.go","old":"\treturn 1","new":"\tx := 1\n\treturn x"}`
	if _, err := (Edit{Root: root}).Run(t.Context(), []byte(in)); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Clean(p))
	if want := "a\r\n\tx := 1\r\n\treturn x\r\n"; string(got) != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
