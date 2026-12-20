package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// FilePath is where the user's config.json lives.
func FilePath(home string) string { return filepath.Join(home, ".clicoder", "config.json") }

// ReadFile reads config.json; a missing file, or an unknown home, is an empty File.
func ReadFile(home string) (File, error) {
	_, f, err := readRaw(home)
	return f, err
}

// Save changes config.json with change, keeping the keys File does not know. The write is atomic.
func Save(home string, change func(*File)) error {
	if home == "" {
		return fmt.Errorf("config: %w", errNoHome)
	}
	raw, f, err := readRaw(home)
	if err != nil {
		return err
	}
	if f.Providers == nil {
		f.Providers = map[string]Provider{}
	}
	change(&f)
	provs, err := mergeProviders(raw["providers"], f.Providers)
	if err != nil {
		return err
	}
	for k, v := range map[string]any{"model": f.Model, "providers": provs, "recent": f.Recent} {
		if err := setKey(raw, k, v); err != nil {
			return err
		}
	}
	b, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	return writeAtomic(FilePath(home), append(b, '\n'))
}

// readRaw reads config.json both as raw keys (for Save) and as a File.
func readRaw(home string) (map[string]json.RawMessage, File, error) {
	raw := map[string]json.RawMessage{}
	if home == "" {
		return raw, File{}, nil
	}
	path := FilePath(home)
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return raw, File{}, nil
	}
	var f File
	if err == nil {
		err = json.Unmarshal(b, &raw)
	}
	if err == nil {
		err = json.Unmarshal(b, &f)
	}
	if err != nil {
		return nil, File{}, fmt.Errorf("config: %s: %w", path, err)
	}
	if raw == nil { // the file is "null"
		raw = map[string]json.RawMessage{}
	}
	return raw, f, nil
}

// mergeProviders writes ps over the "providers" object old, keeping each entry's fields that Provider does not
// know. A provider missing from ps is dropped.
func mergeProviders(old json.RawMessage, ps map[string]Provider) (map[string]map[string]json.RawMessage, error) {
	var prev map[string]map[string]json.RawMessage
	if len(old) > 0 {
		if err := json.Unmarshal(old, &prev); err != nil {
			return nil, fmt.Errorf("config: providers: %w", err)
		}
	}
	out := make(map[string]map[string]json.RawMessage, len(ps))
	for name, p := range ps {
		entry := prev[name]
		if entry == nil {
			entry = map[string]json.RawMessage{}
		}
		for k, v := range map[string]any{"baseURL": p.BaseURL, "keyEnv": p.KeyEnv, "models": p.Models} {
			if err := setKey(entry, k, v); err != nil {
				return nil, err
			}
		}
		out[name] = entry
	}
	return out, nil
}

// setKey sets raw[k] to v, or deletes it when v is empty.
func setKey(raw map[string]json.RawMessage, k string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	switch string(b) {
	case `""`, "null", "{}", "[]":
		delete(raw, k)
	default:
		raw[k] = b
	}
	return nil
}

// writeAtomic writes b to path through a temp file in the same dir, so a crash never leaves half a file.
func writeAtomic(path string, b []byte) error {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real // a symlinked config.json (dotfiles) stays a link
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	tmp, err := os.CreateTemp(dir, "config-*.json")
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	_, err = tmp.Write(b)
	err = errors.Join(err, tmp.Close())
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name()) // best effort: the error below is what matters
		return fmt.Errorf("config: %w", err)
	}
	return nil
}
