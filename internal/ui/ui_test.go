package ui

import (
	"bufio"
	"bytes"
	"clicoder/internal/model"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func TestBand(t *testing.T) {
	got := Band(BandData{
		Cost: 0.0123, CacheRatio: 0.9, Tools: 3, Harness: "a1b2c3d4e5",
		Usage: model.Usage{Input: 100, CacheRead: 900, Output: 420},
	})
	want := "$0.012 · in 1.0k (cache 90%) · out 420 · 3 tool · harness a1b2c3"
	if got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

func TestBandWarn(t *testing.T) {
	got := Band(BandData{Warn: "cache prefix changed"})
	if !strings.HasSuffix(got, " · ⚠ cache prefix changed") {
		t.Fatalf("got %q", got)
	}
	if strings.Contains(Band(BandData{}), "⚠") {
		t.Fatal("warning shown without Warn")
	}
}

func TestBandZeroUsage(t *testing.T) {
	got := Band(BandData{})
	if want := "$0.000 · in 0 (cache 0%) · out 0 · 0 tool · harness "; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestBandMillions(t *testing.T) {
	if got := Band(BandData{Usage: model.Usage{Input: 2_500_000}}); !strings.Contains(got, "in 2.5M") {
		t.Fatalf("got %q", got)
	}
}

func prompter(input string) (*Prompter, *bytes.Buffer) {
	var out bytes.Buffer
	return &Prompter{In: bufio.NewReader(strings.NewReader(input)), Out: &out}, &out
}

func TestPrompterDefaultNo(t *testing.T) {
	p, out := prompter("\n")
	ok, err := p.Approve(context.Background(), "shell", json.RawMessage(`{"command":"make"}`))
	if err != nil || ok.Allow || !strings.Contains(out.String(), "make") {
		t.Fatalf("ok=%v err=%v out=%q", ok, err, out.String())
	}
}

func TestPrompterYes(t *testing.T) {
	p, _ := prompter("Y\r\n")
	ok, err := p.Approve(context.Background(), "shell", json.RawMessage(`{"command":"make"}`))
	if err != nil || !ok.Allow {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}

func TestReadLine(t *testing.T) {
	p, out := prompter("hello\r\nlast")
	if s, err := p.ReadLine(context.Background()); err != nil || s != "hello" || !strings.HasPrefix(out.String(), "> ") {
		t.Fatalf("s=%q err=%v", s, err)
	}
	if s, err := p.ReadLine(context.Background()); err != nil || s != "last" {
		t.Fatalf("partial last line: s=%q err=%v", s, err)
	}
	if _, err := p.ReadLine(context.Background()); err != io.EOF {
		t.Fatalf("err = %v, want io.EOF", err)
	}
}

func TestPrinterOnTool(t *testing.T) {
	var out bytes.Buffer
	p := Printer{Out: &out}
	p.OnText("hi")
	p.OnTool("t1", "read", json.RawMessage(`{"path":"`+strings.Repeat("x", 200)+`"}`))
	s := out.String()
	if !strings.HasPrefix(s, "hi") || !strings.Contains(s, "· read ") || len(s) > 2+120 {
		t.Fatalf("out %q (len %d)", s, len(s))
	}
}

// PowerShell pipes UTF-8 with a BOM; a BOM-only line must read as blank.
func TestReadLineStripsBOM(t *testing.T) {
	p, _ := prompter("\xef\xbb\xbf\r\n")
	if s, err := p.ReadLine(context.Background()); err != nil || s != "" {
		t.Fatalf("s=%q err=%v", s, err)
	}
}

// A CR or ANSI escape must not hide part of the command the user approves.
func TestPrompterShowsControlChars(t *testing.T) {
	p, out := prompter("n\n")
	in, _ := json.Marshal(map[string]string{"command": "git status\rRemove-Item -Recurse x\x1b[2K"})
	if _, err := p.Approve(context.Background(), "shell", in); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	if strings.ContainsAny(s, "\r\x1b") || !strings.Contains(s, `\r`) {
		t.Fatalf("prompt %q", s)
	}
}

func TestBandTest(t *testing.T) {
	if got := Band(BandData{Test: model.TestPass, Harness: "abc"}); !strings.Contains(got, "· test ✓ · harness") {
		t.Fatalf("pass: %q", got)
	}
	if got := Band(BandData{Test: model.TestFail}); !strings.Contains(got, "test ✗") {
		t.Fatalf("fail: %q", got)
	}
	if got := Band(BandData{}); strings.Contains(got, "test") {
		t.Fatalf("none: %q", got)
	}
}
