package tui

import (
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestZones(t *testing.T) {
	z := newZones()
	line := "ab " + z.mark("one", lipgloss.NewStyle().Bold(true).Render("ÅÄ⌃x")) + " " + z.mark("two", "yes")
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1).Render("title\n" + line)
	out := z.scan("header\n" + box)
	if lipgloss.Width(out) != lipgloss.Width(box) {
		t.Fatalf("markers left in output: %q", out)
	}
	// header (y0), border (y1), title (y2), line (y3); content starts at x 2.
	cases := map[[2]int]string{{5, 3}: "one", {8, 3}: "one", {9, 3}: "", {10, 3}: "two", {12, 3}: "two", {13, 3}: "", {5, 2}: ""}
	for p, want := range cases {
		if got := z.at(p[0], p[1]); got != want {
			t.Errorf("at(%d,%d) = %q, want %q", p[0], p[1], got, want)
		}
	}
}
