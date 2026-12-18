package cellgrid

import (
	"fmt"
	"strings"
	"testing"
)

func rowText(g *Grid, y int) string {
	var sb strings.Builder
	for x := 0; x < g.W; x++ {
		if r := g.At(x, y).Rune; r != 0 {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func TestParseText(t *testing.T) {
	tests := []struct {
		name  string
		w, h  int
		frame string
		rows  []string
	}{
		{"plain", 5, 2, "ab\ncd", []string{"ab   ", "cd   "}},
		{"cr ignored", 4, 1, "a\r\n", []string{"a   "}},
		{"truncate", 3, 1, "abcdef", []string{"abc"}},
		{"extra lines", 2, 1, "a\nb\nc", []string{"a "}},
		{"cjk", 6, 1, "a日本b", []string{"a日本b"}},
		{"cjk at end", 3, 1, "ab日", []string{"ab "}},
		{"cjk fits end", 4, 1, "ab日", []string{"ab日"}},
		{"braille box", 4, 1, "⣿─│┌", []string{"⣿─│┌"}},
		{"osc8 bel", 5, 1, "\x1b]8;;http://x\x07link\x1b]8;;\x07", []string{"link "}},
		{"osc8 st", 5, 1, "\x1b]8;;http://x\x1b\\link\x1b]8;;\x1b\\", []string{"link "}},
		{"other csi", 3, 1, "\x1b[2Kab\x1b[?25l", []string{"ab "}},
		{"c0", 3, 1, "a\x07b\tc", []string{"abc"}},
		{"zero width", 3, 1, "a\u200bb", []string{"ab "}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := New(tt.w, tt.h)
			g.Parse(tt.frame)
			for y, want := range tt.rows {
				if got := rowText(g, y); got != want {
					t.Errorf("row %d = %q, want %q", y, got, want)
				}
			}
		})
	}
}

func TestWideCells(t *testing.T) {
	g := New(4, 1)
	g.Parse("\x1b[31m日")
	a, b := g.At(0, 0), g.At(1, 0)
	if a.Rune != '日' || !a.Wide || b.Rune != 0 || b.Wide || a.FG != b.FG {
		t.Errorf("bad wide cells: %+v %+v", *a, *b)
	}
}

func TestSGR(t *testing.T) {
	def := Color{Default: true}
	tests := []struct {
		name   string
		frame  string
		fg, bg Color
		attr   Attr
	}{
		{"24-bit", "\x1b[38;2;1;2;3;48;2;4;5;6mx", Color{R: 1, G: 2, B: 3}, Color{R: 4, G: 5, B: 6}, 0},
		{"256 cube", "\x1b[38;5;196;48;5;21mx", Color{R: 255}, Color{B: 255}, 0},
		{"256 grey", "\x1b[38;5;232mx", Color{R: 8, G: 8, B: 8}, def, 0},
		{"256 low", "\x1b[38;5;9mx", Color{R: 255}, def, 0},
		{"16", "\x1b[31;42mx", Color{R: 0xcd}, Color{G: 0xcd}, 0},
		{"bright", "\x1b[91;102mx", Color{R: 255}, Color{G: 255}, 0},
		{"colon rgb", "\x1b[38:2:7:8:9mx", Color{R: 7, G: 8, B: 9}, def, 0},
		{"colon rgb space", "\x1b[48:2::7:8:9mx", def, Color{R: 7, G: 8, B: 9}, 0},
		{"colon 256", "\x1b[38:5:21mx", Color{B: 255}, def, 0},
		{"colon then more", "\x1b[38:2:7:8:9;1mx", Color{R: 7, G: 8, B: 9}, def, Bold},
		{"reset", "\x1b[1;31;42m\x1b[0mx", def, def, 0},
		{"empty reset", "\x1b[1m\x1b[mx", def, def, 0},
		{"default colours", "\x1b[31;42;39;49mx", def, def, 0},
		{"bold faint", "\x1b[1;2mx", def, def, Bold | Faint},
		{"22", "\x1b[1;2;22mx", def, def, 0},
		{"reverse", "\x1b[7;31mx", Color{R: 0xcd}, def, Reverse},
		{"unreverse", "\x1b[7;27mx", def, def, 0},
		{"italic strike ul", "\x1b[3;9;4mx", def, def, Italic | Strike | Underline},
		{"ul colon", "\x1b[4:3mx", def, def, Underline},
		{"ul colon 0", "\x1b[4;4:0mx", def, def, 0},
		{"clear", "\x1b[3;4;9;23;24;29mx", def, def, 0},
		{"unknown", "\x1b[99;5;1mx", def, def, Bold},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := New(3, 1)
			g.Parse(tt.frame)
			c := g.At(0, 0)
			if c.Rune != 'x' || c.FG != tt.fg || c.BG != tt.bg || c.Attr != tt.attr {
				t.Errorf("got %+v", *c)
			}
		})
	}
}

func TestSGRCarriesOverLines(t *testing.T) {
	g := New(3, 2)
	g.Parse("\x1b[1;31ma\nb")
	c := g.At(0, 1)
	if c.Rune != 'b' || c.FG.R != 0xcd || c.Attr != Bold {
		t.Errorf("got %+v", *c)
	}
	g.Parse("c")
	if c := g.At(0, 0); c.Attr != 0 || !c.FG.Default {
		t.Errorf("state leaked: %+v", *c)
	}
}

func TestDiff(t *testing.T) {
	a, b := New(5, 3), New(5, 3)
	a.Parse("abcde\nfghij\nklmno")
	b.CopyFrom(a)
	var got []string
	rec := func(y, x0, x1 int) { got = append(got, fmt.Sprint(y, ":", x0, "-", x1)) }
	a.Diff(b, rec)
	if len(got) != 0 {
		t.Fatalf("unexpected %v", got)
	}
	a.Parse("abcde\nfXhiJ\nklmno")
	a.Diff(b, rec)
	if fmt.Sprint(got) != "[1:1-5]" {
		t.Errorf("got %v", got)
	}
	got = nil
	a.Parse("abcde\nfghij\nklmn\x1b[1mo")
	a.Diff(b, rec)
	if fmt.Sprint(got) != "[2:4-5]" {
		t.Errorf("got %v", got)
	}
	got = nil
	a.Diff(New(2, 2), rec)
	if fmt.Sprint(got) != "[0:0-5 1:0-5 2:0-5]" {
		t.Errorf("got %v", got)
	}
}

func TestResize(t *testing.T) {
	g := New(4, 2)
	g.Parse("abcd")
	g.Resize(2, 2)
	if len(g.Cells) != 4 || g.At(0, 0).Rune != ' ' || g.At(2, 0) != nil {
		t.Errorf("bad resize")
	}
	g.Resize(4, 4)
	if len(g.Cells) != 16 || g.W != 4 || g.H != 4 {
		t.Errorf("bad resize")
	}
	c := New(1, 1)
	c.CopyFrom(g)
	if c.W != 4 || len(c.Cells) != 16 {
		t.Errorf("bad copy")
	}
}

func benchFrame() string {
	var sb strings.Builder
	chars := []string{"─", "│", "⣿", "⠋", "a", "b", " ", "┌"}
	for y := 0; y < 127; y++ {
		for x := 0; x < 158; x++ {
			if x%5 == 0 {
				fmt.Fprintf(&sb, "\x1b[38;2;%d;%d;%d;48;2;%d;%d;%dm", x, y, x+y, y, x, 3)
			}
			sb.WriteString(chars[(x+y)%len(chars)])
		}
		sb.WriteString("\x1b[0m")
		if y < 126 {
			sb.WriteByte('\n')
		}
	}
	return sb.String()
}

func BenchmarkParse(b *testing.B) {
	frame := benchFrame()
	g := New(158, 127)
	b.ReportAllocs()
	b.SetBytes(int64(len(frame)))
	for i := 0; i < b.N; i++ {
		g.Parse(frame)
	}
}

func TestEmojiSelector(t *testing.T) {
	g := New(8, 1)
	g.Parse("⚠\uFE0F⚠x🔥")
	if c := g.At(0, 0); c.Rune != '⚠' || !c.Emoji {
		t.Errorf("⚠ with VS16: %+v", *c)
	}
	for x := 0; x < g.W; x++ {
		if c := g.At(x, 0); c.Rune != 0 && c.Rune != '⚠' && c.Emoji {
			t.Errorf("cell %d: Emoji is set: %+v", x, *c)
		}
	}
	g2 := New(8, 1)
	g2.Parse("⚠⚠x🔥")
	if c := g2.At(0, 0); c.Emoji {
		t.Errorf("⚠ without VS16 has Emoji set")
	}
	changed := false
	g.Diff(g2, func(y, x0, x1 int) { changed = true })
	if !changed {
		t.Error("Diff does not see the Emoji change")
	}
}
