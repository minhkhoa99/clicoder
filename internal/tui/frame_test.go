package tui

import "testing"

func TestFrameText(t *testing.T) {
	f := NewFrame(6, 1)
	if x := f.Text(0, 0, "a中b", Style{}); x != 4 {
		t.Fatal(x)
	}
	if f.String() != "a中b" {
		t.Fatalf("%q", f.String())
	}
}

func TestFrameWideAtEdge(t *testing.T) {
	f := NewFrame(3, 1)
	f.Text(0, 0, "ab中", Style{})
	if f.String() != "ab" || f.Cells[2].Ch != " " {
		t.Fatalf("%q", f.String())
	}
}

func TestFrameCombining(t *testing.T) {
	f := NewFrame(3, 1)
	f.Text(0, 0, "e\u0302\u0301x", Style{})
	if f.Cells[0].Ch != "e\u0302\u0301" || f.Cells[1].Ch != "x" {
		t.Fatal(f.Cells)
	}
}

func TestFrameWideOverWideHead(t *testing.T) {
	f := NewFrame(6, 1)
	f.Text(1, 0, "中", Style{})
	f.Text(0, 0, "中", Style{})
	if f.Cells[0].Ch != "中" || f.Cells[1].Ch != "" || f.Cells[2].Ch != " " {
		t.Fatalf("%+v", f.Cells[:3])
	}
}
