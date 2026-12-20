package tool

import (
	"clicoder/internal/model"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func write(t *testing.T, root, rel, content string) string {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func run(t *testing.T, tl interface {
	Run(context.Context, json.RawMessage) (string, error)
}, input string,
) (string, error) {
	t.Helper()
	return tl.Run(context.Background(), json.RawMessage(input))
}

func TestResolveRejects(t *testing.T) {
	root := t.TempDir()
	other := t.TempDir()
	paths := []string{"../x", filepath.Join(other, "a.go"), "a/../../x"}
	if runtime.GOOS == "windows" { // elsewhere these are plain names inside root
		paths = append(paths, `..\..\x`, "C:/Windows/win.ini")
	}
	for _, p := range paths {
		if _, err := Resolve(root, p); !errors.Is(err, ErrOutsideRoot) {
			t.Errorf("Resolve(%q) err = %v, want ErrOutsideRoot", p, err)
		}
	}
	flipped := strings.ToLower(root[:1]) + root[1:]
	if strings.ToLower(root[:1]) == root[:1] {
		flipped = strings.ToUpper(root[:1]) + root[1:]
	}
	for _, p := range []string{"sub/../a.go", `sub\b.go`, filepath.Join(flipped, "c.go")} {
		if _, err := Resolve(root, p); err != nil {
			t.Errorf("Resolve(%q) err = %v, want nil", p, err)
		}
	}
}

func TestResolveSymlinkEscape(t *testing.T) {
	root, other := t.TempDir(), t.TempDir()
	link := filepath.Join(root, "out")
	if err := os.Symlink(other, link); err != nil {
		t.Skipf("symlink not permitted: %v", err)
	}
	if _, err := Resolve(root, "out/secret.txt"); !errors.Is(err, ErrOutsideRoot) {
		t.Fatalf("err = %v, want ErrOutsideRoot", err)
	}
}

func TestReadRange(t *testing.T) {
	root := t.TempDir()
	write(t, root, "f.txt", "l1\nl2\nl3\nl4\nl5\nl6\nl7\nl8\nl9\nl10\n")
	got, err := run(t, Read{Root: root}, `{"path":"f.txt","offset":3,"limit":2}`)
	if err != nil || got != "3\tl3\n4\tl4\n[more lines: use offset 5]\n" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestGrepFindsAndSkipsBinary(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a/x.go", "package a\nfunc Hello() {}\n")
	write(t, root, "bin.dat", "Hello\x00binary")
	write(t, root, ".git/HEAD", "Hello")
	got, err := run(t, Grep{Root: root}, `{"pattern":"Hel+o"}`)
	if err != nil {
		t.Fatal(err)
	}
	if got != "a/x.go:2:func Hello() {}\n" {
		t.Fatalf("got %q", got)
	}
	got, _ = run(t, Grep{Root: root}, `{"pattern":"nothing-here"}`)
	if got != "no matches\n" {
		t.Fatalf("no-match output %q", got)
	}
}

func TestEditExactlyOnce(t *testing.T) {
	root := t.TempDir()
	p := write(t, root, "f.go", "a b a")
	if _, err := run(t, Edit{Root: root}, `{"path":"f.go","old":"zzz","new":"y"}`); !errors.Is(err, ErrNoMatch) {
		t.Errorf("0 matches err = %v", err)
	}
	if _, err := run(t, Edit{Root: root}, `{"path":"f.go","old":"a","new":"y"}`); !errors.Is(err, ErrAmbiguous) {
		t.Errorf("2 matches err = %v", err)
	}
	if _, err := run(t, Edit{Root: root}, `{"path":"f.go","old":"b","new":"c"}`); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "a c a" {
		t.Fatalf("content %q", b)
	}
}

func TestEditCreate(t *testing.T) {
	root := t.TempDir()
	if _, err := run(t, Edit{Root: root}, `{"path":"n/new.go","old":"","new":"package n\n"}`); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, Edit{Root: root}, `{"path":"n/new.go","old":"","new":"x"}`); !errors.Is(err, ErrExists) {
		t.Fatalf("create existing err = %v", err)
	}
}

func TestEditPreservesCRLF(t *testing.T) {
	root := t.TempDir()
	p := write(t, root, "w.txt", "a\r\nb\r\n")
	if _, err := run(t, Edit{Root: root}, `{"path":"w.txt","old":"a\nc","new":"x"}`); !errors.Is(err, ErrNoMatch) {
		t.Fatalf("missing text err = %v, want ErrNoMatch", err)
	}
	if _, err := run(t, Edit{Root: root}, `{"path":"w.txt","old":"a\r\nb","new":"x\r\ny"}`); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "x\r\ny\r\n" {
		t.Fatalf("content %q", b)
	}
}

func TestBadInputRejected(t *testing.T) {
	root := t.TempDir()
	for _, in := range []string{`{"path":"a","bogus":1}`, `{}`, `not json`} {
		if _, err := run(t, Read{Root: root}, in); !errors.Is(err, ErrBadInput) {
			t.Errorf("input %s err = %v, want ErrBadInput", in, err)
		}
	}
	if _, err := run(t, Edit{Root: root}, `{"path":"../x","old":"","new":"x"}`); !errors.Is(err, ErrOutsideRoot) {
		t.Errorf("edit outside root err = %v", err)
	}
}

func TestSpecsAreSmall(t *testing.T) {
	set := NewSet(t.TempDir())
	for _, spec := range []model.ToolSpec{set.Read.Spec(), set.Grep.Spec(), set.Edit.Spec()} {
		if n := len(strings.Fields(spec.Description)); n > 25 {
			t.Errorf("%s description has %d words", spec.Name, n)
		}
		var schema struct {
			AdditionalProperties *bool    `json:"additionalProperties"`
			Required             []string `json:"required"`
		}
		if err := json.Unmarshal(spec.Schema, &schema); err != nil {
			t.Fatalf("%s schema: %v", spec.Name, err)
		}
		if schema.AdditionalProperties == nil || *schema.AdditionalProperties || len(schema.Required) == 0 {
			t.Errorf("%s schema must set additionalProperties:false and required", spec.Name)
		}
	}
}
