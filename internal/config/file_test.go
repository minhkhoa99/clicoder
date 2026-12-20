package config

import (
	"bytes"
	"encoding/json"
	"fmt"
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

func TestPushRecent(t *testing.T) {
	if got := PushRecent([]string{"a", "b", "c"}, "b"); !slices.Equal(got, []string{"b", "a", "c"}) {
		t.Fatal(got)
	}
	var r []string
	for i := range 12 {
		r = PushRecent(r, fmt.Sprint(i))
	}
	if len(r) != 10 || r[0] != "11" || r[9] != "2" {
		t.Fatal(r)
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
