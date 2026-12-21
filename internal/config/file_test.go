package config

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// TestMain points the home at an empty dir, so no test reads the user's own config.json.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "clicoder-home")
	if err != nil {
		panic(err)
	}
	_ = os.Setenv("HOME", dir)
	_ = os.Setenv("USERPROFILE", dir)
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func writeConfig(t *testing.T, home, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(home, ".clicoder"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(FilePath(home), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestReadFileMissing(t *testing.T) {
	f, err := ReadFile(t.TempDir())
	if err != nil || f.Model != "" || f.Providers != nil {
		t.Fatal(f, err)
	}
	if f, err = ReadFile(""); err != nil || f.Model != "" {
		t.Fatal(f, err)
	}
}

func TestReadFileBad(t *testing.T) {
	home := t.TempDir()
	writeConfig(t, home, "{")
	if _, err := ReadFile(home); err == nil || !strings.Contains(err.Error(), "config.json") {
		t.Fatal(err)
	}
}

func TestSaveKeepsUnknownKeys(t *testing.T) {
	home := t.TempDir()
	writeConfig(t, home, `{"mouse":false,"x":{"a":1},"providers":{"a":{"baseURL":"u"}}}`)
	err := Save(home, func(f *File) {
		f.Providers["b"] = Provider{BaseURL: "v", KeyEnv: "B_KEY"}
		f.Model = "b/m"
	})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(FilePath(home))
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	var x bytes.Buffer
	if err := json.Compact(&x, raw["x"]); err != nil || string(raw["mouse"]) != "false" || x.String() != `{"a":1}` {
		t.Fatalf("%s", b)
	}
	f, _ := ReadFile(home)
	if f.Model != "b/m" || f.Providers["a"].BaseURL != "u" || f.Providers["b"].KeyEnv != "B_KEY" {
		t.Fatalf("%+v", f)
	}
}

func TestSaveCreates(t *testing.T) {
	home := t.TempDir()
	if err := Save(home, func(f *File) { f.Recent = []string{"a"} }); err != nil {
		t.Fatal(err)
	}
	if f, err := ReadFile(home); err != nil || !slices.Equal(f.Recent, []string{"a"}) {
		t.Fatal(f, err)
	}
	if st, err := os.Stat(FilePath(home)); err != nil || runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatal(st.Mode(), err)
	}
}

func TestLoadModelOrder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	writeConfig(t, home, `{"model":"c/m"}`)
	c, err := Load(nil, env(nil))
	if err != nil || c.Model != "c/m" || c.Explicit["model"] {
		t.Fatal(c, err)
	}
	if c, _ = Load(nil, env(map[string]string{"CLICODER_MODEL": "e/m"})); c.Model != "e/m" {
		t.Fatal(c.Model)
	}
	if c, _ = Load([]string{"--model", "f/m"}, env(nil)); c.Model != "f/m" {
		t.Fatal(c.Model)
	}
	writeConfig(t, home, "{")
	if _, err := Load(nil, env(nil)); err == nil {
		t.Fatal("a bad config.json must stop the start")
	}
}

func TestSaveKeepsUnknownProviderFields(t *testing.T) {
	home := t.TempDir()
	writeConfig(t, home, `{"providers":{"a":{"baseURL":"u","headers":{"X":"1"}},"b":{"baseURL":"v","name":"B"}}}`)
	err := Save(home, func(f *File) {
		p := f.Providers["b"]
		p.Models = []string{"m"}
		f.Providers["b"] = p
		f.Model = "b/m"
	})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(FilePath(home))
	var x bytes.Buffer
	_ = json.Compact(&x, b)
	for _, want := range []string{`"headers":{"X":"1"}`, `"name":"B"`, `"models":["m"]`} {
		if !strings.Contains(x.String(), want) {
			t.Errorf("no %s in %s", want, x.String())
		}
	}
}

func TestSaveNullFile(t *testing.T) {
	home := t.TempDir()
	writeConfig(t, home, "null")
	if err := Save(home, func(f *File) { f.Model = "m" }); err != nil {
		t.Fatal(err)
	}
	if f, _ := ReadFile(home); f.Model != "m" {
		t.Fatal(f)
	}
}

func TestReadFileMouse(t *testing.T) {
	home := t.TempDir()
	if f, _ := ReadFile(home); f.Mouse != nil {
		t.Fatal("no key: nil")
	}
	writeConfig(t, home, `{"mouse":false}`)
	if f, err := ReadFile(home); err != nil || f.Mouse == nil || *f.Mouse {
		t.Fatal(f, err)
	}
}
