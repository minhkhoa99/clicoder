package hook

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const maxTimeout = 600

// Load reads ~/.clicoder/hooks.json, then the project's .clicoder/hooks.json when the user
// has trusted that exact content with --trust-hooks. Missing files are fine.
func Load(home, root string) ([]Spec, []string, error) {
	var specs []Spec
	var warns []string
	if home != "" {
		s, err := readFile(hooksPath(home))
		if err != nil {
			return nil, nil, err
		}
		specs = append(specs, s...)
	}
	if sameDir(home, root) { // run from home: the project file is the global one, loaded above
		return specs, warns, nil
	}
	p := hooksPath(root)
	data, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return specs, warns, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("hooks: %w", err)
	}
	if !trusted(home, root, data) {
		warns = append(warns, p+" is not trusted, so its hooks are skipped. Review it, then run clicoder --trust-hooks")
		return specs, warns, nil
	}
	s, err := parse(p, data)
	return append(specs, s...), warns, err
}

// Trust records the current content of the project's hooks.json as trusted for root.
func Trust(home, root string) error {
	if home == "" {
		return ErrNoHome
	}
	data, err := os.ReadFile(hooksPath(root))
	if err != nil {
		return fmt.Errorf("trust hooks: %w", err)
	}
	t := readTrust(home)
	t[trustKey(root)] = digest(data)
	out, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return fmt.Errorf("trust hooks: %w", err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".clicoder"), 0o755); err != nil {
		return fmt.Errorf("trust hooks: %w", err)
	}
	if err := os.WriteFile(trustPath(home), out, 0o600); err != nil {
		return fmt.Errorf("trust hooks: %w", err)
	}
	return nil
}

func readFile(p string) ([]Spec, error) {
	data, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("hooks: %w", err)
	}
	return parse(p, data)
}

// parse decodes and validates one hooks.json.
func parse(p string, data []byte) ([]Spec, error) {
	var f hooksFile
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrBadHooks, p, err)
	}
	for i, s := range f.Hooks {
		if _, ok := ParseName(s.Event); !ok {
			return nil, fmt.Errorf("%w: %s: hook %d: unknown event %q", ErrBadHooks, p, i, s.Event)
		}
		if strings.TrimSpace(s.Command) == "" {
			return nil, fmt.Errorf("%w: %s: hook %d: empty command", ErrBadHooks, p, i)
		}
		if _, err := path.Match(s.Match, ""); err != nil {
			return nil, fmt.Errorf("%w: %s: hook %d: bad match %q: %w", ErrBadHooks, p, i, s.Match, err)
		}
		if s.Timeout < 0 || s.Timeout > maxTimeout {
			return nil, fmt.Errorf("%w: %s: hook %d: timeout must be 0..%d seconds", ErrBadHooks, p, i, maxTimeout)
		}
	}
	return f.Hooks, nil
}

func trusted(home, root string, data []byte) bool {
	return home != "" && readTrust(home)[trustKey(root)] == digest(data)
}

// readTrust returns the trusted digests by root; a missing or bad file trusts nothing.
func readTrust(home string) map[string]string {
	t := map[string]string{}
	data, err := os.ReadFile(trustPath(home))
	if err == nil {
		_ = json.Unmarshal(data, &t) // a corrupt file trusts nothing; Trust rewrites it
	}
	if t == nil {
		t = map[string]string{}
	}
	return t
}

func trustKey(root string) string {
	abs, err := filepath.Abs(root)
	if err != nil {
		abs = root
	}
	return filepath.Clean(abs)
}

func digest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func hooksPath(dir string) string  { return filepath.Join(dir, ".clicoder", "hooks.json") }
func trustPath(home string) string { return filepath.Join(home, ".clicoder", "trusted-hooks.json") }

func sameDir(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	fa, errA := os.Stat(a)
	fb, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(fa, fb)
}
