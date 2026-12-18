package guiterm

import (
	"image/color"
	"testing"
)

// TestWideRightHalf makes sure that the cell after a wide character does
// not erase the right half of the glyph.
func TestWideRightHalf(t *testing.T) {
	f, err := NewFonts("JetBrains Mono", 11, 96)
	if err != nil {
		t.Skip("no fonts:", err)
	}
	bg := color.RGBA{0, 0, 0, 255}
	for _, frames := range [][]string{{"日x"}, {"ab", "日x"}} {
		r := NewRenderer(f, 4, 1, color.RGBA{255, 255, 255, 255}, bg)
		for _, fr := range frames {
			r.Frame(fr)
		}
		img := r.Tiles[0]
		lit := 0
		for y := 0; y < f.CellH; y++ {
			for x := f.CellW; x < 2*f.CellW; x++ {
				if img.RGBAAt(x, y) != bg {
					lit++
				}
			}
		}
		if lit == 0 {
			t.Errorf("frames %q: the right half of the wide glyph is empty", frames)
		}
	}
}

// colours counts the pixels in the first n cells that are not the
// background, and the distinct strong colours among them.
func cellColors(r *Renderer, n int, bg color.RGBA) (lit int, colours map[color.RGBA]bool) {
	f := r.F
	colours = map[color.RGBA]bool{}
	img := r.Tiles[0]
	for y := 0; y < f.CellH; y++ {
		for x := 0; x < n*f.CellW; x++ {
			c := img.RGBAAt(x, y)
			if c == bg {
				continue
			}
			lit++
			colours[color.RGBA{c.R / 64, c.G / 64, c.B / 64, 255}] = true
		}
	}
	return
}

// isGrey reports that every pixel is a blend of fg and bg, which are grey.
func isGrey(r *Renderer, n int) bool {
	img := r.Tiles[0]
	for y := 0; y < r.F.CellH; y++ {
		for x := 0; x < n*r.F.CellW; x++ {
			c := img.RGBAAt(x, y)
			if c.R != c.G || c.G != c.B {
				return false
			}
		}
	}
	return true
}

func TestEmojiColor(t *testing.T) {
	f, err := NewFonts("JetBrains Mono", 11, 96)
	if err != nil {
		t.Skip("no fonts:", err)
	}
	if f.emojiFace('🔥') == nil {
		t.Skip("no colour emoji font")
	}
	bg := color.RGBA{0, 0, 0, 255}
	draw := func(s string) *Renderer {
		r := NewRenderer(f, 6, 1, color.RGBA{255, 255, 255, 255}, bg)
		r.Frame(s)
		return r
	}
	r := draw("🔥")
	lit, cols := cellColors(r, 2, bg)
	if lit == 0 || len(cols) < 2 || isGrey(r, 2) {
		t.Errorf("🔥: %d lit pixels, %d colours: not in colour", lit, len(cols))
	}
	// Both cells have a part of the glyph.
	for x0 := 0; x0 < 2; x0++ {
		n := 0
		for y := 0; y < f.CellH; y++ {
			for x := x0 * f.CellW; x < (x0+1)*f.CellW; x++ {
				if r.Tiles[0].RGBAAt(x, y) != bg {
					n++
				}
			}
		}
		if n == 0 {
			t.Errorf("🔥: cell %d is empty", x0)
		}
	}
	if r := draw("⚠"); !isGrey(r, 1) {
		t.Error("⚠ without the selector is not mono")
	}
	r = draw("⚠\uFE0F")
	if _, cols := cellColors(r, 2, bg); len(cols) < 2 || isGrey(r, 2) {
		t.Error("⚠ with the selector is not in colour")
	}
}
