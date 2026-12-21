package tui

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

func numbered(n int) string {
	var sb strings.Builder
	for i := 1; i <= n; i++ {
		sb.WriteString(strconv.Itoa(i) + "\n")
	}
	return sb.String()
}

func TestDiffTextEdit(t *testing.T) {
	got := diffText(numbered(10), strings.Replace(numbered(10), "5\n", "five\n", 1))
	want := " 3\t3\n 4\t4\n-5\t5\n+5\tfive\n 6\t6\n 7\t7\n"
	if got != want {
		t.Fatalf("%q", got)
	}
}

func TestDiffTextHunks(t *testing.T) {
	after := strings.Replace(strings.Replace(numbered(30), "\n2\n", "\nB\n", 1), "\n20\n", "\nT\n", 1)
	got := diffText(numbered(30), after)
	if strings.Count(got, "~\n") != 1 || !strings.HasPrefix(got, " 1\t1\n-2\t2\n+2\tB\n") {
		t.Fatalf("%q", got)
	}
	if !strings.HasSuffix(got, "~\n 18\t18\n 19\t19\n-20\t20\n+20\tT\n 21\t21\n 22\t22\n") {
		t.Fatalf("%q", got)
	}
}

func TestDiffTextCreate(t *testing.T) {
	if got := diffText("", "a\nb\n"); got != "+1\ta\n+2\tb\n" {
		t.Fatalf("%q", got)
	}
}

func TestDiffTextEqual(t *testing.T) {
	if got := diffText("a\nb\n", "a\r\nb\r\n"); got != "" {
		t.Fatalf("%q", got)
	}
}

func TestDiffTextCRLF(t *testing.T) {
	if got := diffText("a\r\nb\r\n", "a\nc\n"); got != " 1\ta\n-2\tb\n+2\tc\n" {
		t.Fatalf("%q", got)
	}
}

func TestDiffTextInsertMiddle(t *testing.T) {
	if got := diffText("a\nb\nc\n", "a\nx\nb\nc\n"); got != " 1\ta\n+2\tx\n 3\tb\n 4\tc\n" {
		t.Fatalf("%q", got)
	}
}

func TestDiffTextBigMiddle(t *testing.T) {
	var a, b strings.Builder
	for i := range 3000 {
		a.WriteString("a" + strconv.Itoa(i) + "\n")
		b.WriteString("b" + strconv.Itoa(i) + "\n")
	}
	start := time.Now()
	got := diffText(a.String(), b.String())
	if time.Since(start) > time.Second || !strings.HasPrefix(got, "-1\ta0\n") {
		t.Fatal(time.Since(start), got[:20])
	}
}

func TestDiffRows(t *testing.T) {
	rows := diffRows(" 9\tx\n-10\told\n+10\t"+strings.Repeat("y", 50)+"\n~\n", 20)
	if len(rows) != 4 {
		t.Fatal(len(rows))
	}
	text := func(l mdLine) string {
		var sb strings.Builder
		for _, s := range l {
			sb.WriteString(s.Text)
		}
		return sb.String()
	}
	if got := text(rows[0]); got != " 9   x" || rows[0][0].St != stGray {
		t.Fatalf("%q", got)
	}
	if got := text(rows[1]); got != "10 - old" || rows[1][0].St.FG != colRed {
		t.Fatalf("%q %+v", got, rows[1])
	}
	if got := text(rows[2]); strWidth(got) != 20 || rows[2][len(rows[2])-1].St.FG != colGreen {
		t.Fatalf("%q", got)
	}
	if got := text(rows[3]); got != "⋮" {
		t.Fatalf("%q", got)
	}
}
