// Package cellgrid turns a terminal frame into a fixed grid of cells.
package cellgrid

import (
	"strings"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

// Color is an RGB colour. Default is true when the colour is the default (theme) colour.
type Color struct {
	R, G, B uint8
	Default bool
}

// Attr is a set of text attribute flags.
type Attr uint8

const (
	Bold Attr = 1 << iota
	Faint
	Italic
	Underline
	Reverse
	Strike
)

// Cell is one terminal cell. Rune is 0 for the right half of a wide
// character (Wide on the left half is true). Rune ' ' is a blank.
type Cell struct {
	Rune   rune // the first rune of the grapheme cluster
	FG, BG Color
	Attr   Attr
	Wide   bool
	Emoji  bool // the cluster has the variation selector U+FE0F
}

// Grid is a fixed grid of cells, row major.
type Grid struct {
	W, H  int
	Cells []Cell
	rows  []row // the rows of the last Parse
}

var blank = Cell{Rune: ' ', FG: Color{Default: true}, BG: Color{Default: true}}

var palette16 = [16][3]uint8{
	{0x00, 0x00, 0x00}, {0xcd, 0x00, 0x00}, {0x00, 0xcd, 0x00}, {0xcd, 0xcd, 0x00},
	{0x00, 0x00, 0xee}, {0xcd, 0x00, 0xcd}, {0x00, 0xcd, 0xcd}, {0xe5, 0xe5, 0xe5},
	{0x7f, 0x7f, 0x7f}, {0xff, 0x00, 0x00}, {0x00, 0xff, 0x00}, {0xff, 0xff, 0x00},
	{0x5c, 0x5c, 0xff}, {0xff, 0x00, 0xff}, {0x00, 0xff, 0xff}, {0xff, 0xff, 0xff},
}

var cubeLevels = [6]uint8{0, 95, 135, 175, 215, 255}

func palette(n int) Color {
	switch {
	case n < 0 || n > 255:
		return Color{Default: true}
	case n < 16:
		p := palette16[n]
		return Color{R: p[0], G: p[1], B: p[2]}
	case n < 232:
		n -= 16
		return Color{R: cubeLevels[n/36], G: cubeLevels[n/6%6], B: cubeLevels[n%6]}
	}
	v := uint8(8 + 10*(n-232))
	return Color{R: v, G: v, B: v}
}

// New returns a cleared grid of size w by h.
func New(w, h int) *Grid {
	g := &Grid{}
	g.Resize(w, h)
	return g
}

// Resize sets the size and clears the grid. It allocates only when needed.
func (g *Grid) Resize(w, h int) {
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	g.W, g.H = w, h
	if cap(g.Cells) < w*h {
		g.Cells = make([]Cell, w*h)
	} else {
		g.Cells = g.Cells[:w*h]
	}
	g.clear()
}

func (g *Grid) clear() {
	for i := range g.Cells {
		g.Cells[i] = blank
	}
	g.rows = nil
}

// At returns the cell at x, y, or nil when outside the grid.
func (g *Grid) At(x, y int) *Cell {
	if x < 0 || y < 0 || x >= g.W || y >= g.H {
		return nil
	}
	return &g.Cells[y*g.W+x]
}

// CopyFrom copies other into g and resizes g if needed.
func (g *Grid) CopyFrom(other *Grid) {
	g.W, g.H = other.W, other.H
	if cap(g.Cells) < len(other.Cells) {
		g.Cells = make([]Cell, len(other.Cells))
	} else {
		g.Cells = g.Cells[:len(other.Cells)]
	}
	copy(g.Cells, other.Cells)
	g.rows = append(g.rows[:0], other.rows...)
}

// Diff calls fn for each row that differs from prev, with the range
// [x0,x1) from the first to the last changed cell. If the sizes differ,
// it reports every row in full.
func (g *Grid) Diff(prev *Grid, fn func(y, x0, x1 int)) {
	if prev == nil || prev.W != g.W || prev.H != g.H {
		for y := 0; y < g.H; y++ {
			fn(y, 0, g.W)
		}
		return
	}
	for y := 0; y < g.H; y++ {
		if y < len(g.rows) && y < len(prev.rows) && g.rows[y].ok && g.rows[y] == prev.rows[y] {
			// The same text from the same start state gives the same cells.
			continue
		}
		a := g.Cells[y*g.W : (y+1)*g.W]
		b := prev.Cells[y*g.W : (y+1)*g.W]
		x0 := 0
		for x0 < g.W && a[x0] == b[x0] {
			x0++
		}
		if x0 == g.W {
			continue
		}
		x1 := g.W
		for x1 > x0 && a[x1-1] == b[x1-1] {
			x1--
		}
		fn(y, x0, x1)
	}
}

type parser struct {
	fg, bg Color
	attr   Attr
}

var reset = parser{fg: Color{Default: true}, bg: Color{Default: true}}

// row is the text of one grid row in the last Parse and the SGR state at
// its start and at its end.
type row struct {
	line       string
	start, end parser
	ok         bool
}

// Parse fills the grid from frame. Lines longer than W are cut and extra
// lines are ignored. The SGR state carries across lines. A row that has
// the same text and the same start state as in the last Parse of this
// grid is not parsed again.
func (g *Grid) Parse(frame string) {
	if len(g.rows) != g.H {
		g.rows = make([]row, g.H)
	}
	st := reset
	y := 0
	for y < g.H && len(frame) > 0 {
		line := frame
		if k := strings.IndexByte(frame, '\n'); k >= 0 {
			line, frame = frame[:k], frame[k+1:]
		} else {
			frame = ""
		}
		r := &g.rows[y]
		if r.ok && r.start == st && r.line == line {
			st = r.end
		} else {
			*r = row{line: line, start: st, ok: true}
			g.parseRow(y, line, &st)
			r.end = st
		}
		y++
	}
	for ; y < g.H; y++ {
		r := &g.rows[y]
		if !r.ok || r.line != "" || r.start != reset {
			g.clearRow(y)
			*r = row{start: reset, end: reset, ok: true}
		}
	}
}

func (g *Grid) clearRow(y int) {
	cells := g.Cells[y*g.W : (y+1)*g.W]
	for i := range cells {
		cells[i] = blank
	}
}

// parseRow clears row y and fills it from line.
func (g *Grid) parseRow(y int, line string, st *parser) {
	g.clearRow(y)
	cells := g.Cells[y*g.W : (y+1)*g.W]
	x := 0
	n := len(line)
	for i := 0; i < n; {
		c := line[i]
		switch {
		case c >= 0x20 && c < 0x7f:
			if x < g.W {
				cells[x] = Cell{Rune: rune(c), FG: st.fg, BG: st.bg, Attr: st.attr}
			}
			x++
			i++
		case c == 0x1b:
			i = g.escape(line, i, st)
		case c < 0x20 || c == 0x7f:
			i++
		default:
			r, n := utf8.DecodeRuneInString(line[i:])
			w := 1
			emoji := false
			if !narrow(r) || !simpleNext(line[i+n:]) {
				// The slow path: a rune that can be wide, or one that can
				// have combining runes after it.
				var cl string
				cl, _, w, _ = uniseg.FirstGraphemeClusterInString(line[i:], -1)
				n = len(cl)
				emoji = strings.Contains(cl, "\uFE0F")
				if w <= 0 {
					i += n
					continue
				}
			}
			i += n
			if w > 2 {
				w = 2
			}
			if w == 2 {
				if x+1 < g.W {
					cells[x] = Cell{Rune: r, FG: st.fg, BG: st.bg, Attr: st.attr, Wide: true, Emoji: emoji}
					cells[x+1] = Cell{FG: st.fg, BG: st.bg, Attr: st.attr}
				} else if x < g.W {
					cells[x] = Cell{Rune: ' ', FG: st.fg, BG: st.bg, Attr: st.attr}
				}
			} else if x < g.W {
				cells[x] = Cell{Rune: r, FG: st.fg, BG: st.bg, Attr: st.attr, Emoji: emoji}
			}
			x += w
		}
	}
}

// simpleNext reports that the text after a narrow rune cannot join it in
// one grapheme cluster: the text is empty, or it starts with an ASCII
// byte or with a narrow rune.
func simpleNext(s string) bool {
	if len(s) == 0 || s[0] < 0x80 {
		return true
	}
	r, _ := utf8.DecodeRuneInString(s)
	return narrow(r)
}

// escape handles the escape sequence at s[i] and returns the next index.
func (g *Grid) escape(s string, i int, st *parser) int {
	n := len(s)
	i++
	if i >= n {
		return i
	}
	switch s[i] {
	case '[':
		i++
		var params [32]int
		var colon [32]bool
		np := 0
		cur, sepColon := 0, false
		for i < n {
			c := s[i]
			if c >= '0' && c <= '9' {
				if cur < 1<<20 {
					cur = cur*10 + int(c-'0')
				}
				i++
				continue
			}
			if c == ';' || c == ':' {
				if np < len(params) {
					params[np] = cur
					colon[np] = sepColon
					np++
				}
				cur, sepColon = 0, c == ':'
				i++
				continue
			}
			if c >= 0x20 && c <= 0x3f { // other parameter or intermediate bytes
				i++
				continue
			}
			if c >= 0x40 && c <= 0x7e {
				i++
				if c == 'm' {
					if np < len(params) {
						params[np] = cur
						colon[np] = sepColon
						np++
					}
					st.sgr(params[:np], colon[:np])
				}
				return i
			}
			return i // malformed: stop
		}
		return i
	case ']', 'P', '_', '^', 'X':
		i++
		for i < n {
			if s[i] == 0x07 {
				return i + 1
			}
			if s[i] == 0x1b {
				if i+1 < n && s[i+1] == '\\' {
					return i + 2
				}
				return i
			}
			i++
		}
		return i
	}
	for i < n && s[i] >= 0x20 && s[i] <= 0x2f {
		i++
	}
	if i < n {
		i++
	}
	return i
}

func (st *parser) sgr(p []int, colon []bool) {
	for k := 0; k < len(p); k++ {
		v := p[k]
		switch {
		case v == 0:
			*st = reset
		case v == 1:
			st.attr |= Bold
		case v == 2:
			st.attr |= Faint
		case v == 3:
			st.attr |= Italic
		case v == 4:
			if k+1 < len(p) && colon[k+1] {
				k++
				if p[k] == 0 {
					st.attr &^= Underline
				} else {
					st.attr |= Underline
				}
				for k+1 < len(p) && colon[k+1] {
					k++
				}
			} else {
				st.attr |= Underline
			}
		case v == 7:
			st.attr |= Reverse
		case v == 9:
			st.attr |= Strike
		case v == 21 || v == 24:
			st.attr &^= Underline
		case v == 22:
			st.attr &^= Bold | Faint
		case v == 23:
			st.attr &^= Italic
		case v == 27:
			st.attr &^= Reverse
		case v == 29:
			st.attr &^= Strike
		case v >= 30 && v <= 37:
			st.fg = palette(v - 30)
		case v >= 90 && v <= 97:
			st.fg = palette(v - 90 + 8)
		case v >= 40 && v <= 47:
			st.bg = palette(v - 40)
		case v >= 100 && v <= 107:
			st.bg = palette(v - 100 + 8)
		case v == 39:
			st.fg = Color{Default: true}
		case v == 49:
			st.bg = Color{Default: true}
		case v == 38 || v == 48:
			dst := &st.fg
			if v == 48 {
				dst = &st.bg
			}
			k = extColor(p, colon, k, dst)
		}
	}
}

// extColor reads the arguments of 38 or 48 at p[k] and returns the index
// of the last argument used.
func extColor(p []int, colon []bool, k int, dst *Color) int {
	if k+1 >= len(p) {
		return k
	}
	switch p[k+1] {
	case 5:
		if k+2 >= len(p) {
			return len(p) - 1
		}
		*dst = palette(p[k+2])
		return k + 2
	case 2:
		j := k + 2
		// the colon form may carry an empty colour space id: 38:2::r:g:b
		m := 0
		for q := j; q < len(p) && colon[q]; q++ {
			m++
		}
		if colon[k+1] && m >= 4 {
			j++
		}
		if len(p)-j < 3 {
			return len(p) - 1
		}
		*dst = Color{R: clamp(p[j]), G: clamp(p[j+1]), B: clamp(p[j+2])}
		return j + 2
	}
	return k + 1
}

func clamp(v int) uint8 {
	if v > 255 {
		return 255
	}
	return uint8(v)
}

// narrow reports runes that are always one cell wide: Latin, arrows, box
// drawing, blocks, most geometric shapes and Braille.
func narrow(r rune) bool {
	return (r >= 0xa0 && r < 0x300) || (r >= 0x2010 && r < 0x2028) || (r >= 0x2030 && r < 0x205f) || (r >= 0x2190 && r < 0x2200) ||
		(r >= 0x2500 && r < 0x25fd) || (r >= 0x2800 && r < 0x2900)
}
