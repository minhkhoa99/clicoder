package hook

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeHooks(t *testing.T, dir, body string) string {
	t.Helper()
	p := filepath.Join(dir, ".clicoder", "hooks.json")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestGlobalHooksLoad(t *testing.T) {
	home := t.TempDir()
	writeHooks(t, home, `{"hooks":[{"event":"pre-step","command":"g"}]}`)
	specs, warns, err := Load(home, t.TempDir())
	if err != nil || len(warns) != 0 || len(specs) != 1 || specs[0].Command != "g" {
		t.Fatalf("specs %+v, warns %q, err %v", specs, warns, err)
	}
}

func TestProjectHooksNeedTrust(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	p := writeHooks(t, root, `{"hooks":[{"event":"pre-step","command":"p"}]}`)
	specs, warns, err := Load(home, root)
	if err != nil || len(specs) != 0 || len(warns) != 1 || !strings.Contains(warns[0], "--trust-hooks") {
		t.Fatalf("untrusted: specs %+v, warns %q, err %v", specs, warns, err)
	}
	if err := Trust(home, root); err != nil {
		t.Fatal(err)
	}
	if specs, warns, err = Load(home, root); err != nil || len(warns) != 0 || len(specs) != 1 {
		t.Fatalf("trusted: specs %+v, warns %q, err %v", specs, warns, err)
	}
	if err := os.WriteFile(p, []byte(`{"hooks":[{"event":"pre-step","command":"evil"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if specs, warns, _ = Load(home, root); len(specs) != 0 || len(warns) != 1 {
		t.Fatalf("edited: specs %+v, warns %q", specs, warns)
	}
}

func TestTrustNeedsHome(t *testing.T) {
	root := t.TempDir()
	writeHooks(t, root, `{"hooks":[]}`)
	if err := Trust("", root); !errors.Is(err, ErrNoHome) {
		t.Fatalf("err = %v", err)
	}
	if specs, warns, _ := Load("", root); len(specs) != 0 || len(warns) != 1 {
		t.Fatalf("no home: specs %+v, warns %q", specs, warns)
	}
}

func TestHooksValidation(t *testing.T) {
	for name, body := range map[string]string{
		"bad event":     `{"hooks":[{"event":"pre-tools","command":"x"}]}`,
		"empty command": `{"hooks":[{"event":"pre-step","command":" "}]}`,
		"timeout":       `{"hooks":[{"event":"pre-step","command":"x","timeout":601}]}`,
		"bad json":      `{"hooks":`,
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			p := writeHooks(t, home, body)
			_, _, err := Load(home, t.TempDir())
			if !errors.Is(err, ErrBadHooks) || !strings.Contains(err.Error(), p) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestHomeAsRootLoadsOnce(t *testing.T) {
	home := t.TempDir()
	writeHooks(t, home, `{"hooks":[{"event":"pre-step","command":"g"}]}`)
	specs, warns, err := Load(home, home)
	if err != nil || len(specs) != 1 || len(warns) != 0 {
		t.Fatalf("specs %+v, warns %q, err %v", specs, warns, err)
	}
}

func TestBadMatchRejected(t *testing.T) {
	home := t.TempDir()
	writeHooks(t, home, `{"hooks":[{"event":"pre-tool","match":"[shell","command":"exit 2"}]}`)
	if _, _, err := Load(home, t.TempDir()); !errors.Is(err, ErrBadHooks) || !strings.Contains(err.Error(), "match") {
		t.Fatalf("err = %v", err)
	}
}
