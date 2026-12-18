package cellgrid

import (
	"math/rand"
	"strings"
	"testing"
)

// TestParseRowCache parses a series of changed frames into one grid and
// compares each result with a new grid that parses the frame from nothing.
func TestParseRowCache(t *testing.T) {
	parts := []string{
		"abc", " ", "─┤╭╮", "⣿⡇⠁", "日本", "🔥", "⚠\uFE0F", "⚠", "e\u0301", "é",
		"\x1b[1m", "\x1b[0m", "\x1b[38;2;10;20;30m", "\x1b[48;5;200m", "\x1b[3;4m",
		"\x1b[22m", "\x1b]8;;http://x\x1b\\", "°·×", "←↑", "\u200d", "👨\u200d👩",
	}
	rnd := rand.New(rand.NewSource(1))
	line := func() string {
		var b strings.Builder
		for n := rnd.Intn(12); n > 0; n-- {
			b.WriteString(parts[rnd.Intn(len(parts))])
		}
		return b.String()
	}
	const w, h = 20, 8
	lines := make([]string, h+2)
	for i := range lines {
		lines[i] = line()
	}
	g := New(w, h)
	prev := New(w, h)
	for frame := 0; frame < 3000; frame++ {
		// Change some lines, and sometimes the number of lines.
		for k := rnd.Intn(3); k > 0; k-- {
			lines[rnd.Intn(len(lines))] = line()
		}
		n := h - 3 + rnd.Intn(6)
		text := strings.Join(lines[:n], "\n")
		g.Parse(text)
		want := New(w, h)
		want.Parse(text)
		for i := range want.Cells {
			if g.Cells[i] != want.Cells[i] {
				t.Fatalf("frame %d: cell %d,%d: got %+v, want %+v\n%q", frame, i%w, i/w, g.Cells[i], want.Cells[i], text)
			}
		}
		// Diff must report each changed row, as the renderer uses it.
		changed := map[int]bool{}
		g.Diff(prev, func(y, x0, x1 int) { changed[y] = true })
		for y := 0; y < h; y++ {
			same := true
			for x := 0; x < w; x++ {
				if g.Cells[y*w+x] != prev.Cells[y*w+x] {
					same = false
				}
			}
			if !same && !changed[y] {
				t.Fatalf("frame %d: Diff does not report row %d", frame, y)
			}
		}
		g, prev = prev, g
	}
}
