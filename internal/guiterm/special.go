package guiterm

import (
	"image"
	"math"
)

// drawSpecial draws the box drawing, block and Braille characters as
// shapes, so that they join without gaps between the cells. It returns
// false for other runes.
func drawSpecial(m *image.Alpha, r rune, w, h int) bool {
	switch {
	case r >= 0x2580 && r <= 0x259f:
		drawBlock(m, r, w, h)
	case r >= 0x2800 && r <= 0x28ff:
		drawBraille(m, r, w, h)
	case r >= 0x256d && r <= 0x2570:
		drawRound(m, r, w, h)
	default:
		a, ok := boxArms[r]
		if !ok {
			return false
		}
		drawBox(m, a, w, h)
	}
	return true
}

func rect(m *image.Alpha, x0, y0, x1, y1 int, a uint8) {
	b := m.Bounds()
	x0, y0 = max(x0, 0), max(y0, 0)
	x1, y1 = min(x1, b.Max.X), min(y1, b.Max.Y)
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			m.Pix[y*m.Stride+x] = a
		}
	}
}

func drawBlock(m *image.Alpha, r rune, w, h int) {
	ey := func(n int) int { return (h*n + 4) / 8 }
	ex := func(n int) int { return (w*n + 4) / 8 }
	hw, hh := w/2, h/2
	switch {
	case r == 0x2580:
		rect(m, 0, 0, w, hh, 255)
	case r >= 0x2581 && r <= 0x2588:
		rect(m, 0, h-ey(int(r-0x2580)), w, h, 255)
	case r >= 0x2589 && r <= 0x258f:
		rect(m, 0, 0, ex(int(0x2590-r)), h, 255)
	case r == 0x2590:
		rect(m, hw, 0, w, h, 255)
	case r >= 0x2591 && r <= 0x2593:
		rect(m, 0, 0, w, h, uint8(64*(r-0x2590)))
	case r == 0x2594:
		rect(m, 0, 0, w, ey(1), 255)
	case r == 0x2595:
		rect(m, w-ex(1), 0, w, h, 255)
	default:
		// Quadrants 2596–259F: bits are upper left, upper right, lower
		// left, lower right.
		q := map[rune]int{0x2596: 4, 0x2597: 8, 0x2598: 1, 0x2599: 1 | 4 | 8, 0x259a: 1 | 8,
			0x259b: 1 | 2 | 4, 0x259c: 1 | 2 | 8, 0x259d: 2, 0x259e: 2 | 4, 0x259f: 2 | 4 | 8}[r]
		if q&1 != 0 {
			rect(m, 0, 0, hw, hh, 255)
		}
		if q&2 != 0 {
			rect(m, hw, 0, w, hh, 255)
		}
		if q&4 != 0 {
			rect(m, 0, hh, hw, h, 255)
		}
		if q&8 != 0 {
			rect(m, hw, hh, w, h, 255)
		}
	}
}

func drawBraille(m *image.Alpha, r rune, w, h int) {
	bits := int(r - 0x2800)
	pos := [8][2]int{{0, 0}, {0, 1}, {0, 2}, {1, 0}, {1, 1}, {1, 2}, {0, 3}, {1, 3}}
	d := max(1, w/4)
	for i, p := range pos {
		if bits&(1<<i) == 0 {
			continue
		}
		cx := w * (2*p[0] + 1) / 4
		cy := h * (2*p[1] + 1) / 8
		rect(m, cx-d/2, cy-d/2, cx-d/2+d, cy-d/2+d, 255)
	}
}

// arms gives the line weight to the top, right, bottom and left: 0 none,
// 1 light, 2 heavy.
type arms [4]uint8

var boxArms = map[rune]arms{
	'─': {0, 1, 0, 1}, '━': {0, 2, 0, 2}, '│': {1, 0, 1, 0}, '┃': {2, 0, 2, 0},
	'┌': {0, 1, 1, 0}, '┐': {0, 0, 1, 1}, '└': {1, 1, 0, 0}, '┘': {1, 0, 0, 1},
	'┏': {0, 2, 2, 0}, '┓': {0, 0, 2, 2}, '┗': {2, 2, 0, 0}, '┛': {2, 0, 0, 2},
	'├': {1, 1, 1, 0}, '┤': {1, 0, 1, 1}, '┬': {0, 1, 1, 1}, '┴': {1, 1, 0, 1}, '┼': {1, 1, 1, 1},
	'┣': {2, 2, 2, 0}, '┫': {2, 0, 2, 2}, '┳': {0, 2, 2, 2}, '┻': {2, 2, 0, 2}, '╋': {2, 2, 2, 2},
	'╴': {0, 0, 0, 1}, '╵': {1, 0, 0, 0}, '╶': {0, 1, 0, 0}, '╷': {0, 0, 1, 0},
}

// thick gives the line thickness in pixels. kitty uses 1 pt for light
// lines and 2 pt for heavy lines, rounded up: 2 and 3 pixels at 96 dpi.
func thick(weight uint8) int {
	if weight == 2 {
		return 3
	}
	return 2
}

// drawBox draws the lines as kitty does: a line of thickness t starts at
// (size-t)/2.
func drawBox(m *image.Alpha, a arms, w, h int) {
	var tv, th int // the thickest vertical and horizontal arm
	for i, wt := range a {
		if wt == 0 {
			continue
		}
		if i%2 == 0 {
			tv = max(tv, thick(wt))
		} else {
			th = max(th, thick(wt))
		}
	}
	vx, hy := (w-tv)/2, (h-th)/2
	if t := thick(a[0]); a[0] > 0 {
		rect(m, (w-t)/2, 0, (w-t)/2+t, hy+th, 255)
	}
	if t := thick(a[2]); a[2] > 0 {
		rect(m, (w-t)/2, hy, (w-t)/2+t, h, 255)
	}
	if t := thick(a[1]); a[1] > 0 {
		rect(m, vx, (h-t)/2, w, (h-t)/2+t, 255)
	}
	if t := thick(a[3]); a[3] > 0 {
		rect(m, 0, (h-t)/2, vx+tv, (h-t)/2+t, 255)
	}
}

// drawRound draws ╭ ╮ ╯ ╰ as a quarter circle that joins the straight
// lines at the cell edges.
func drawRound(m *image.Alpha, r rune, w, h int) {
	t := thick(1)
	x0, y0 := (w-t)/2, (h-t)/2 // the first pixel of the lines
	lx, ly := float64(x0)+float64(t)/2, float64(y0)+float64(t)/2
	rad := math.Min(lx, ly)
	var sx, sy float64 // the direction from the line centre to the arc centre
	switch r {
	case '╭':
		sx, sy = 1, 1
	case '╮':
		sx, sy = -1, 1
	case '╯':
		sx, sy = -1, -1
	case '╰':
		sx, sy = 1, -1
	}
	ox, oy := lx+sx*rad, ly+sy*rad
	half := float64(t) / 2
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			// Only the quarter that faces the corner.
			if (px-ox)*sx > 0.5 || (py-oy)*sy > 0.5 {
				continue
			}
			d := math.Abs(math.Hypot(px-ox, py-oy)-rad) - half
			if a := 0.5 - d; a > 0 {
				v := uint8(math.Min(a, 1) * 255)
				if v > m.Pix[y*m.Stride+x] {
					m.Pix[y*m.Stride+x] = v
				}
			}
		}
	}
	// The straight parts from the arc to the cell edges.
	if sy > 0 {
		rect(m, x0, int(oy), x0+t, h, 255)
	} else {
		rect(m, x0, 0, x0+t, int(math.Ceil(oy)), 255)
	}
	if sx > 0 {
		rect(m, int(ox), y0, w, y0+t, 255)
	} else {
		rect(m, 0, y0, int(math.Ceil(ox)), y0+t, 255)
	}
}
