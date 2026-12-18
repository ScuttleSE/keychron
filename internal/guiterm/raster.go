// Package guiterm draws a cell grid into images, without a terminal.
// It is a spike: see docs/rework/gui-spike.md.
package guiterm

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"

	"github.com/ScuttleSE/keychron/internal/cellgrid"
)

// TileW and TileH are the size of one tile in cells. Only tiles with
// changed cells are drawn again and sent to the GPU again.
const TileW, TileH = 32, 16

// Fonts holds the font faces of the renderer.
type Fonts struct {
	Family                            string
	Regular, Bold, Italic, BoldItalic font.Face
	// Icons is the font for icons (private use runes). As in kitty, an
	// icon is scaled to fill its cells, and it uses two cells when a blank
	// cell follows it.
	Icons                *Font
	iconFaces            map[float64]font.Face
	files                map[string]font.Face // the faces by "path#index"
	fallback             map[fallbackKey]font.Face
	emoji                map[rune]*ftFace // colour emoji faces, nil when none
	size, dpi            float64
	CellW, CellH, Ascent int
}

type fallbackKey struct {
	r  rune
	st Style
}

// NewFonts finds the faces of the family with fontconfig, as kitty does.
// The cell size comes from the font: the advance of "0" and the line
// height, rounded up.
func NewFonts(family string, size, dpi float64) (*Fonts, error) {
	fs := &Fonts{
		Family: family, size: size, dpi: dpi,
		files:    map[string]font.Face{},
		fallback: map[fallbackKey]font.Face{},
		emoji:    map[rune]*ftFace{},
	}
	for st, dst := range []*font.Face{&fs.Regular, &fs.Bold, &fs.Italic, &fs.BoldItalic} {
		path, ok := fcMatch(family, Style(st), 0)
		if !ok {
			return nil, fmt.Errorf("fontconfig finds no font for %q", family)
		}
		f, err := fs.file(path)
		if err != nil {
			return nil, err
		}
		*dst = f
	}
	m := fs.Regular.Metrics()
	adv, _ := fs.Regular.GlyphAdvance('0')
	fs.CellW = int(math.Ceil(float64(adv) / 64))
	fs.CellH = int(math.Ceil(float64(m.Height) / 64))
	asc := float64(m.Ascent) / 64
	fs.Ascent = int(math.Ceil(asc))
	return fs, nil
}

func (fs *Fonts) file(path string) (font.Face, error) {
	if f, ok := fs.files[path]; ok {
		return f, nil
	}
	f, err := LoadFace(path, fs.size, fs.dpi)
	if err != nil {
		return nil, err
	}
	fs.files[path] = f
	return f, nil
}

// face returns the face for the rune in the style: the face of the
// family, or a fallback face from fontconfig. It returns nil when no font
// has the rune.
func (fs *Fonts) face(r rune, st Style) font.Face {
	f := []font.Face{fs.Regular, fs.Bold, fs.Italic, fs.BoldItalic}[st]
	if hasGlyph(f, r) {
		return f
	}
	k := fallbackKey{r, st}
	if f, ok := fs.fallback[k]; ok {
		return f
	}
	f = nil
	if path, ok := fcMatch(fs.Family, st, r); ok {
		if ff, err := fs.file(path); err == nil && hasGlyph(ff, r) {
			f = ff
		}
	}
	fs.fallback[k] = f
	return f
}

// emojiFace returns a colour font face that has the rune, or nil. As
// kitty does, it asks fontconfig for colour fonts.
func (fs *Fonts) emojiFace(r rune) *ftFace {
	if f, ok := fs.emoji[r]; ok {
		return f
	}
	var res *ftFace
	// Some mono icon fonts claim to be colour fonts: check for a colour glyph.
	for _, path := range fcColorFonts(fs.Family, r) {
		if ff, err := fs.file(path); err == nil {
			if cf, ok := ff.(*ftFace); ok && cf.color && hasGlyph(cf, r) && cf.ColorGlyph(r, 64, 64) != nil {
				res = cf
				break
			}
		}
	}
	fs.emoji[r] = res
	return res
}

// emojiPresentation reports runes that are drawn as emoji by default
// (the Unicode property Emoji_Presentation).
func emojiPresentation(r rune) bool {
	if r < 0x231a {
		return false
	}
	if r >= 0x1f000 {
		for _, v := range emojiHigh {
			if r >= v[0] && r <= v[1] {
				return true
			}
		}
		return false
	}
	for _, v := range emojiLow {
		if r >= v[0] && r <= v[1] {
			return true
		}
	}
	return false
}

var emojiLow = [][2]rune{
	{0x231a, 0x231b}, {0x23e9, 0x23ec}, {0x23f0, 0x23f0}, {0x23f3, 0x23f3},
	{0x25fd, 0x25fe}, {0x2614, 0x2615}, {0x2648, 0x2653}, {0x267f, 0x267f},
	{0x2693, 0x2693}, {0x26a1, 0x26a1}, {0x26aa, 0x26ab}, {0x26bd, 0x26be},
	{0x26c4, 0x26c5}, {0x26ce, 0x26ce}, {0x26d4, 0x26d4}, {0x26ea, 0x26ea},
	{0x26f2, 0x26f3}, {0x26f5, 0x26f5}, {0x26fa, 0x26fa}, {0x26fd, 0x26fd},
	{0x2705, 0x2705}, {0x270a, 0x270b}, {0x2728, 0x2728}, {0x274c, 0x274c},
	{0x274e, 0x274e}, {0x2753, 0x2755}, {0x2757, 0x2757}, {0x2795, 0x2797},
	{0x27b0, 0x27b0}, {0x27bf, 0x27bf}, {0x2b1b, 0x2b1c}, {0x2b50, 0x2b50},
	{0x2b55, 0x2b55},
}

var emojiHigh = [][2]rune{
	{0x1f004, 0x1f004}, {0x1f0cf, 0x1f0cf}, {0x1f18e, 0x1f18e}, {0x1f191, 0x1f19a},
	{0x1f1e6, 0x1f1ff}, {0x1f201, 0x1f201}, {0x1f21a, 0x1f21a}, {0x1f22f, 0x1f22f},
	{0x1f232, 0x1f236}, {0x1f238, 0x1f23a}, {0x1f250, 0x1f251}, {0x1f300, 0x1f320},
	{0x1f32d, 0x1f335}, {0x1f337, 0x1f37c}, {0x1f37e, 0x1f393}, {0x1f3a0, 0x1f3ca},
	{0x1f3cf, 0x1f3d3}, {0x1f3e0, 0x1f3f0}, {0x1f3f4, 0x1f3f4}, {0x1f3f8, 0x1f43e},
	{0x1f440, 0x1f440}, {0x1f442, 0x1f4fc}, {0x1f4ff, 0x1f53d}, {0x1f54b, 0x1f54e},
	{0x1f550, 0x1f567}, {0x1f57a, 0x1f57a}, {0x1f595, 0x1f596}, {0x1f5a4, 0x1f5a4},
	{0x1f5fb, 0x1f64f}, {0x1f680, 0x1f6c5}, {0x1f6cc, 0x1f6cc}, {0x1f6d0, 0x1f6d2},
	{0x1f6d5, 0x1f6d7}, {0x1f6dc, 0x1f6df}, {0x1f6eb, 0x1f6ec}, {0x1f6f4, 0x1f6fc},
	{0x1f7e0, 0x1f7eb}, {0x1f7f0, 0x1f7f0}, {0x1f90c, 0x1f93a}, {0x1f93c, 0x1f945},
	{0x1f947, 0x1f9ff}, {0x1fa70, 0x1fa7c}, {0x1fa80, 0x1fa8a}, {0x1fa8e, 0x1fac6},
	{0x1fac8, 0x1fac8}, {0x1facd, 0x1fadc}, {0x1fadf, 0x1faea}, {0x1faef, 0x1faf8},
}

type glyphKey struct {
	r    rune
	attr cellgrid.Attr
	wide bool
}

// Renderer keeps the tiles of the window image.
type Renderer struct {
	F      *Fonts
	FG, BG color.RGBA // the default colours
	grid   *cellgrid.Grid
	prev   *cellgrid.Grid
	glyphs map[glyphKey]*image.Alpha
	colors map[glyphKey]*image.RGBA // colour emoji, nil when none
	Tiles  []*image.RGBA            // row major, TilesX × TilesY
	Dirty  []bool
	TilesX int
	TilesY int
	first  bool
}

// NewRenderer makes a renderer for a grid of w × h cells.
func NewRenderer(f *Fonts, w, h int, fg, bg color.RGBA) *Renderer {
	r := &Renderer{F: f, FG: fg, BG: bg, glyphs: map[glyphKey]*image.Alpha{}, colors: map[glyphKey]*image.RGBA{}}
	r.Resize(w, h)
	return r
}

// GridW and GridH give the grid size in cells.
func (r *Renderer) GridW() int { return r.grid.W }
func (r *Renderer) GridH() int { return r.grid.H }

// Resize changes the grid size and draws everything again.
func (r *Renderer) Resize(w, h int) {
	r.grid = cellgrid.New(w, h)
	r.prev = cellgrid.New(w, h)
	r.TilesX = (w + TileW - 1) / TileW
	r.TilesY = (h + TileH - 1) / TileH
	r.Tiles = make([]*image.RGBA, r.TilesX*r.TilesY)
	r.Dirty = make([]bool, len(r.Tiles))
	for i := range r.Tiles {
		r.Tiles[i] = image.NewRGBA(image.Rect(0, 0, TileW*r.F.CellW, TileH*r.F.CellH))
	}
	r.first = true
}

// Frame parses the frame and draws the changed cells. It returns the
// number of changed cells.
func (r *Renderer) Frame(frame string) int {
	r.grid.Parse(frame)
	n := 0
	if r.first {
		r.first = false
		for y := 0; y < r.grid.H; y++ {
			for x := 0; x < r.grid.W; x++ {
				r.drawCell(x, y)
			}
		}
		n = r.grid.W * r.grid.H
	} else {
		r.grid.Diff(r.prev, func(y, x0, x1 int) {
			// A wide glyph can cover the cell to its right: draw one more cell on each side.
			if x0 > 0 {
				x0--
			}
			if x1 < r.grid.W {
				x1++
			}
			for x := x0; x < x1; x++ {
				r.drawCell(x, y)
			}
			n += x1 - x0
		})
	}
	r.grid, r.prev = r.prev, r.grid
	return n
}

func (r *Renderer) color(c cellgrid.Color, def color.RGBA) color.RGBA {
	if c.Default {
		return def
	}
	return color.RGBA{c.R, c.G, c.B, 255}
}

func pua(r rune) bool {
	return (r >= 0xe000 && r <= 0xf8ff) || (r >= 0xf0000 && r <= 0xffffd)
}

// iconWide reports an icon in cell x, y that uses the blank cell after it.
func (r *Renderer) iconWide(x, y int) bool {
	c := r.grid.At(x, y)
	if c == nil || !pua(c.Rune) || r.F.Icons == nil || x+1 >= r.grid.W || c.Wide {
		return false
	}
	n := r.grid.At(x+1, y)
	return n.Rune == ' ' && n.BG == c.BG && n.Attr&cellgrid.Reverse == c.Attr&cellgrid.Reverse
}

func (r *Renderer) drawCell(x, y int) {
	if x > 0 && (r.iconWide(x-1, y) || r.grid.At(x-1, y).Wide) {
		// The icon or the wide character on the left covers this cell.
		x--
	}
	c := *r.grid.At(x, y)
	c.Wide = c.Wide || r.iconWide(x, y)
	fg, bg := r.color(c.FG, r.FG), r.color(c.BG, r.BG)
	if c.Attr&cellgrid.Reverse != 0 {
		fg, bg = bg, fg
	}
	if c.Attr&cellgrid.Faint != 0 {
		fg.R = uint8((int(fg.R) + int(bg.R)) / 2)
		fg.G = uint8((int(fg.G) + int(bg.G)) / 2)
		fg.B = uint8((int(fg.B) + int(bg.B)) / 2)
	}
	ti := (y/TileH)*r.TilesX + x/TileW
	r.Dirty[ti] = true
	img := r.Tiles[ti]
	cw, ch := r.F.CellW, r.F.CellH
	ox, oy := (x%TileW)*cw, (y%TileH)*ch
	fill(img, ox, oy, cw, ch, bg)
	if c.Rune == 0 || c.Rune == ' ' {
		return
	}
	if !pua(c.Rune) && (c.Emoji || emojiPresentation(c.Rune)) {
		if cm := r.colorGlyph(c.Rune, c.Wide); cm != nil {
			faint := c.Attr&cellgrid.Faint != 0
			over(img, ox, oy, cm, 0, cw, ch, faint)
			if c.Wide && x+1 < r.grid.W {
				ti2 := (y/TileH)*r.TilesX + (x+1)/TileW
				r.Dirty[ti2] = true
				img2 := r.Tiles[ti2]
				ox2 := ((x + 1) % TileW) * cw
				fill(img2, ox2, oy, cw, ch, bg)
				over(img2, ox2, oy, cm, cw, cw, ch, faint)
				lines(img2, ox2, oy, c.Attr, fg, r.F.Ascent, cw, ch)
			}
			lines(img, ox, oy, c.Attr, fg, r.F.Ascent, cw, ch)
			return
		}
	}
	m := r.glyph(c.Rune, c.Attr&(cellgrid.Bold|cellgrid.Italic), c.Wide)
	if m == nil {
		return
	}
	// A wide glyph is two cells wide. The right half goes to the next
	// cell, which can be in the next tile, so it is drawn cell by cell.
	blend(img, ox, oy, m, 0, cw, ch, fg)
	if c.Wide && x+1 < r.grid.W {
		ti2 := (y/TileH)*r.TilesX + (x+1)/TileW
		r.Dirty[ti2] = true
		img2 := r.Tiles[ti2]
		ox2 := ((x + 1) % TileW) * cw
		fill(img2, ox2, oy, cw, ch, bg)
		blend(img2, ox2, oy, m, cw, cw, ch, fg)
		lines(img2, ox2, oy, c.Attr, fg, r.F.Ascent, cw, ch)
	}
	lines(img, ox, oy, c.Attr, fg, r.F.Ascent, cw, ch)
}

// lines draws the underline and the strike line of one cell.
func lines(img *image.RGBA, ox, oy int, attr cellgrid.Attr, fg color.RGBA, ascent, cw, ch int) {
	if attr&cellgrid.Underline != 0 {
		fill(img, ox, oy+ascent+2, cw, 1, fg)
	}
	if attr&cellgrid.Strike != 0 {
		fill(img, ox, oy+ch/2, cw, 1, fg)
	}
}

func fill(img *image.RGBA, x, y, w, h int, c color.RGBA) {
	for j := y; j < y+h; j++ {
		p := img.Pix[j*img.Stride+x*4 : j*img.Stride+(x+w)*4]
		for i := 0; i < len(p); i += 4 {
			p[i], p[i+1], p[i+2], p[i+3] = c.R, c.G, c.B, 255
		}
	}
}

// blend draws w × h pixels of mask m, from column mx, at x, y in colour c.
func blend(img *image.RGBA, x, y int, m *image.Alpha, mx, w, h int, c color.RGBA) {
	for j := 0; j < h; j++ {
		mrow := m.Pix[j*m.Stride+mx : j*m.Stride+mx+w]
		p := img.Pix[(y+j)*img.Stride+x*4:]
		for i, a := range mrow {
			if a == 0 {
				continue
			}
			k := i * 4
			if a == 255 {
				p[k], p[k+1], p[k+2] = c.R, c.G, c.B
				continue
			}
			// Blend in linear light, as kitty does. Blending the sRGB
			// values makes light text on a dark background too thin.
			ia := 255 - uint32(a)
			p[k] = fromLinear[(uint32(toLinear[c.R])*uint32(a)+uint32(toLinear[p[k]])*ia)/255]
			p[k+1] = fromLinear[(uint32(toLinear[c.G])*uint32(a)+uint32(toLinear[p[k+1]])*ia)/255]
			p[k+2] = fromLinear[(uint32(toLinear[c.B])*uint32(a)+uint32(toLinear[p[k+2]])*ia)/255]
		}
	}
}

// colorGlyph returns the colour glyph of an emoji, or nil when no colour
// font has it.
func (r *Renderer) colorGlyph(ru rune, wide bool) *image.RGBA {
	k := glyphKey{r: ru, wide: wide}
	if m, ok := r.colors[k]; ok {
		return m
	}
	w := r.F.CellW
	if wide {
		w *= 2
	}
	var m *image.RGBA
	if f := r.F.emojiFace(ru); f != nil {
		m = f.ColorGlyph(ru, w, r.F.CellH)
	}
	r.colors[k] = m
	return m
}

// over draws w × h pixels of the premultiplied image m, from column mx,
// at x, y over the pixels there. When faint is true, the alpha is halved.
func over(img *image.RGBA, x, y int, m *image.RGBA, mx, w, h int, faint bool) {
	for j := 0; j < h; j++ {
		src := m.Pix[j*m.Stride+mx*4:]
		p := img.Pix[(y+j)*img.Stride+x*4:]
		for i := 0; i < w; i++ {
			k := i * 4
			a := uint32(src[k+3])
			if a == 0 {
				continue
			}
			sr, sg, sb := uint32(src[k]), uint32(src[k+1]), uint32(src[k+2])
			if faint {
				a, sr, sg, sb = a/2, sr/2, sg/2, sb/2
			}
			ia := 255 - a
			p[k] = uint8(min(255, sr+uint32(p[k])*ia/255))
			p[k+1] = uint8(min(255, sg+uint32(p[k+1])*ia/255))
			p[k+2] = uint8(min(255, sb+uint32(p[k+2])*ia/255))
		}
	}
}

func (r *Renderer) glyph(ru rune, attr cellgrid.Attr, wide bool) *image.Alpha {
	k := glyphKey{ru, attr, wide}
	if m, ok := r.glyphs[k]; ok {
		return m
	}
	cw, ch := r.F.CellW, r.F.CellH
	w := cw
	if wide {
		w *= 2
	}
	m := image.NewAlpha(image.Rect(0, 0, w, ch))
	if pua(ru) && r.F.Icons != nil && r.drawIcon(m, ru, w, ch) {
		r.glyphs[k] = m
		return m
	}
	if !drawSpecial(m, ru, cw, ch) {
		st := Regular
		switch {
		case attr&cellgrid.Bold != 0 && attr&cellgrid.Italic != 0:
			st = BoldItalic
		case attr&cellgrid.Bold != 0:
			st = Bold
		case attr&cellgrid.Italic != 0:
			st = Italic
		}
		face := r.F.face(ru, st)
		if face == nil {
			// No font has the rune: draw a box, as kitty does.
			drawMissing(m, w, ch)
		} else {
			dot := fixed.P(0, r.F.Ascent)
			// Centre glyphs that are narrower than the cells, for example
			// fallback glyphs in a wide cell.
			if adv, ok := face.GlyphAdvance(ru); ok {
				if off := (fixed.I(w) - adv) / 2; off > 0 {
					dot.X += off
				}
			}
			dr, mask, mp, _, ok := face.Glyph(dot, ru)
			if ok {
				for y := dr.Min.Y; y < dr.Max.Y; y++ {
					for x := dr.Min.X; x < dr.Max.X; x++ {
						if x < 0 || y < 0 || x >= w || y >= ch {
							continue
						}
						_, _, _, a := mask.At(mp.X+x-dr.Min.X, mp.Y+y-dr.Min.Y).RGBA()
						m.Pix[y*m.Stride+x] = uint8(a >> 8)
					}
				}
			}
		}
	}
	r.glyphs[k] = m
	return m
}

func hasGlyph(f font.Face, r rune) bool {
	_, ok := f.GlyphAdvance(r)
	if !ok {
		return false
	}
	// opentype faces report an advance for missing glyphs (.notdef), so
	// check the bounds as well.
	b, _, ok := f.GlyphBounds(r)
	return ok && (b.Max.X > b.Min.X || r == ' ')
}

// iconFace returns the icon face for a font size.
func (f *Fonts) iconFace(size float64) font.Face {
	if f.iconFaces == nil {
		f.iconFaces = map[float64]font.Face{}
	}
	if fc, ok := f.iconFaces[size]; ok {
		return fc
	}
	fc, err := f.Icons.Face(size, f.dpi)
	if err != nil {
		return nil
	}
	f.iconFaces[size] = fc
	return fc
}

// drawIcon scales the icon so that it fills w × h pixels, and puts it in
// the centre. It returns false when the icon font does not have the rune.
func (r *Renderer) drawIcon(m *image.Alpha, ru rune, w, h int) bool {
	base := r.F.iconFace(r.F.size)
	if base == nil || !hasGlyph(base, ru) {
		return false
	}
	b, _, _ := base.GlyphBounds(ru)
	bw := float64(b.Max.X-b.Min.X) / 64
	bh := float64(b.Max.Y-b.Min.Y) / 64
	if bw <= 0 || bh <= 0 {
		return false
	}
	// As in kitty, an icon fits in a square of the font size (the em box),
	// not in the cells.
	em := math.Round(r.F.size * r.F.dpi / 72)
	scale := math.Min(math.Min(float64(w), em)/bw, math.Min(float64(h), em)/bh)
	// Round the size to make fewer faces.
	size := math.Floor(r.F.size*scale*4) / 4
	face := r.F.iconFace(size)
	if face == nil {
		return false
	}
	b, _, _ = face.GlyphBounds(ru)
	gw := b.Max.X - b.Min.X
	gh := b.Max.Y - b.Min.Y
	dot := fixed.Point26_6{
		// The em box starts at the left edge of the cell.
		X: (fixed.Int26_6(math.Min(float64(w), em)*64)-gw)/2 - b.Min.X,
		// The em box starts on a whole pixel, rounded down in the cell.
		Y: fixed.I(int(math.Ceil((float64(h)-math.Min(float64(h), em))/2))) +
			(fixed.Int26_6(math.Min(float64(h), em)*64)-gh)/2 - b.Min.Y,
	}
	dr, mask, mp, _, ok := face.Glyph(dot, ru)
	if !ok {
		return false
	}
	for y := dr.Min.Y; y < dr.Max.Y; y++ {
		for x := dr.Min.X; x < dr.Max.X; x++ {
			if x < 0 || y < 0 || x >= w || y >= h {
				continue
			}
			_, _, _, a := mask.At(mp.X+x-dr.Min.X, mp.Y+y-dr.Min.Y).RGBA()
			m.Pix[y*m.Stride+x] = uint8(a >> 8)
		}
	}
	return true
}

// toLinear maps an sRGB value to linear light (0–4095). fromLinear maps
// back.
var (
	toLinear   [256]uint16
	fromLinear [4096]uint8
)

func init() {
	for i := range toLinear {
		v := float64(i) / 255
		if v <= 0.04045 {
			v /= 12.92
		} else {
			v = math.Pow((v+0.055)/1.055, 2.4)
		}
		toLinear[i] = uint16(math.Round(v * 4095))
	}
	for i := range fromLinear {
		v := float64(i) / 4095
		if v <= 0.0031308 {
			v *= 12.92
		} else {
			v = 1.055*math.Pow(v, 1/2.4) - 0.055
		}
		fromLinear[i] = uint8(math.Round(v * 255))
	}
}

func drawMissing(m *image.Alpha, w, h int) {
	x0, y0, x1, y1 := 1, h/5, w-1, h-h/5
	rect(m, x0, y0, x1, y0+1, 255)
	rect(m, x0, y1-1, x1, y1, 255)
	rect(m, x0, y0, x0+1, y1, 255)
	rect(m, x1-1, y0, x1, y1, 255)
}

// SetColors changes the default colours. It draws all cells again when
// they change.
func (r *Renderer) SetColors(fg, bg color.RGBA) {
	if fg == r.FG && bg == r.BG {
		return
	}
	r.FG, r.BG = fg, bg
	r.first = true
}

// Origin gives the position of the grid in a window of w × h pixels with
// pad pixels of padding. As in kitty, the grid is in the centre.
func (r *Renderer) Origin(w, h, pad int) image.Point {
	return image.Pt(pad+(w-2*pad-r.grid.W*r.F.CellW)/2, pad+(h-2*pad-r.grid.H*r.F.CellH)/2)
}

// Image draws the tiles into one image of w × h pixels.
func (r *Renderer) Image(w, h, pad int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fill(img, 0, 0, w, h, r.BG)
	o := r.Origin(w, h, pad)
	cw, ch := r.F.CellW, r.F.CellH
	grid := image.Rect(o.X, o.Y, o.X+r.grid.W*cw, o.Y+r.grid.H*ch)
	for i, t := range r.Tiles {
		tx, ty := i%r.TilesX, i/r.TilesX
		p := image.Pt(o.X+tx*TileW*cw, o.Y+ty*TileH*ch)
		// The tiles at the right and bottom edges are larger than the grid.
		dst := t.Bounds().Add(p).Intersect(grid)
		draw.Draw(img, dst, t, dst.Min.Sub(p), draw.Src)
	}
	return img
}

// Glyphs gives the number of glyphs in the cache.
func (r *Renderer) Glyphs() int { return len(r.glyphs) }
