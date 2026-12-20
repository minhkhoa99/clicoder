package tui

import "testing"

func TestRuneWidth(t *testing.T) {
	cases := map[rune]int{'a': 1, 'ệ': 1, '\u0301': 0, '\u200d': 0, '中': 2, '😀': 2, 'ｱ': 1}
	for r, want := range cases {
		if got := runeWidth(r); got != want {
			t.Errorf("%U: %d, want %d", r, got, want)
		}
	}
}

func TestClusters(t *testing.T) {
	rs := []rune("ae\u0302\u0301b") // a, ế (decomposed), b
	if clusterEnd(rs, 1) != 4 || prevCluster(rs, 4) != 1 || strWidth(string(rs)) != 3 {
		t.Fatal(clusterEnd(rs, 1), prevCluster(rs, 4), strWidth(string(rs)))
	}
}

func TestRuneWidthEmoji(t *testing.T) {
	for _, r := range "✅❌⭐⚡⌚⏳☕♈⚽⛔✨❓➕⬛🀄🈚🉐😀" {
		if runeWidth(r) != 2 {
			t.Errorf("%U: %d", r, runeWidth(r))
		}
	}
	for _, r := range "aă→✓★☺─┃▀é" {
		if runeWidth(r) != 1 {
			t.Errorf("%U: %d", r, runeWidth(r))
		}
	}
}

func TestLeadingZeroWidthIsOneColumn(t *testing.T) {
	if strWidth("\u0301a") != 2 || strWidth("e\u0301") != 1 {
		t.Fatal(strWidth("\u0301a"), strWidth("e\u0301"))
	}
	f := NewFrame(4, 1)
	f.Text(0, 0, "\u0301a", Style{})
	if f.Cells[0].Ch != " \u0301" || f.Cells[1].Ch != "a" {
		t.Fatalf("%+v", f.Cells[:2])
	}
}
