package guiterm

/*
#cgo pkg-config: freetype2
#include <ft2build.h>
#include FT_FREETYPE_H

static FT_GlyphSlot slot(FT_Face f) { return f->glyph; }
static FT_Size_Metrics *sizeMetrics(FT_Face f) { return &f->size->metrics; }
static void designMetrics(FT_Face f, int *upem, int *height, int *asc, int *desc) {
	*upem = f->units_per_EM; *height = f->height; *asc = f->ascender; *desc = f->descender;
}
static int hasColor(FT_Face f) { return FT_HAS_COLOR(f) ? 1 : 0; }
static int scalable(FT_Face f) { return FT_IS_SCALABLE(f) ? 1 : 0; }
static int numStrikes(FT_Face f) { return FT_HAS_FIXED_SIZES(f) ? f->num_fixed_sizes : 0; }
static int strikePpem(FT_Face f, int i) { return (f->available_sizes[i].y_ppem + 32) >> 6; }
*/
import "C"

import (
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"unsafe"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

// FreeType draws the glyphs, as in kitty. kitty uses the fontconfig
// settings of the font. For JetBrains Mono these are hinting with the
// style "slight", which is FT_LOAD_TARGET_LIGHT, and grey antialiasing.
const loadFlags = C.FT_LOAD_TARGET_LIGHT

var (
	ftMu  sync.Mutex
	ftLib C.FT_Library
)

func library() (C.FT_Library, error) {
	if ftLib == nil {
		if e := C.FT_Init_FreeType(&ftLib); e != 0 {
			return nil, fmt.Errorf("freetype: init: error %d", int(e))
		}
	}
	return ftLib, nil
}

// Font is a font file. FreeType reads it from memory, so the bytes must
// stay alive.
type Font struct {
	data  []byte
	index int
}

// LoadFont loads one font file (.ttf, .otf or .ttc). For a collection,
// "path#n" selects font n. The default is font 0.
func LoadFont(path string) (*Font, error) {
	index := 0
	if i := strings.LastIndexByte(path, '#'); i >= 0 {
		n, err := strconv.Atoi(path[i+1:])
		if err != nil {
			return nil, fmt.Errorf("%s: the font number is not a number", path)
		}
		path, index = path[:i], n
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return &Font{data: b, index: index}, nil
}

// ftFace is a FreeType face at one size. It implements font.Face.
type ftFace struct {
	f    C.FT_Face
	font *Font
	emPx float64 // the font size in pixels
	// color is true for a font with colour glyphs.
	color bool
}

// Face makes a face of the font at size points and dpi.
func (fo *Font) Face(size, dpi float64) (font.Face, error) {
	ftMu.Lock()
	defer ftMu.Unlock()
	lib, err := library()
	if err != nil {
		return nil, err
	}
	var f C.FT_Face
	if e := C.FT_New_Memory_Face(lib, (*C.FT_Byte)(unsafe.Pointer(&fo.data[0])), C.FT_Long(len(fo.data)), C.FT_Long(fo.index), &f); e != 0 {
		return nil, fmt.Errorf("freetype: open face: error %d", int(e))
	}
	emPx := size * dpi / 72
	if C.scalable(f) == 0 && C.numStrikes(f) > 0 {
		// A bitmap font has fixed sizes: use the strike nearest to the size.
		best := 0
		for i := 1; i < int(C.numStrikes(f)); i++ {
			if math.Abs(float64(C.strikePpem(f, C.int(i)))-emPx) < math.Abs(float64(C.strikePpem(f, C.int(best)))-emPx) {
				best = i
			}
		}
		if e := C.FT_Select_Size(f, C.FT_Int(best)); e != 0 {
			C.FT_Done_Face(f)
			return nil, fmt.Errorf("freetype: select size: error %d", int(e))
		}
	} else if e := C.FT_Set_Char_Size(f, 0, C.FT_F26Dot6(size*64+0.5), C.FT_UInt(dpi+0.5), C.FT_UInt(dpi+0.5)); e != 0 {
		C.FT_Done_Face(f)
		return nil, fmt.Errorf("freetype: set size: error %d", int(e))
	}
	return &ftFace{f: f, font: fo, emPx: emPx, color: C.hasColor(f) != 0}, nil
}

// LoadFace loads one font file at a size.
func LoadFace(path string, size, dpi float64) (font.Face, error) {
	fo, err := LoadFont(path)
	if err != nil {
		return nil, err
	}
	return fo.Face(size, dpi)
}

func (f *ftFace) Close() error {
	ftMu.Lock()
	defer ftMu.Unlock()
	C.FT_Done_Face(f.f)
	return nil
}

func (f *ftFace) index(r rune) C.FT_UInt { return C.FT_Get_Char_Index(f.f, C.FT_ULong(r)) }

var errNoGlyph = errors.New("no glyph")

// load loads the glyph of r into the glyph slot. It holds ftMu.
func (f *ftFace) load(r rune, render, color bool) (C.FT_GlyphSlot, error) {
	gi := f.index(r)
	if gi == 0 {
		return nil, errNoGlyph
	}
	flags := C.FT_Int32(loadFlags)
	if render {
		flags |= C.FT_LOAD_RENDER
	}
	if color {
		flags |= C.FT_LOAD_COLOR
	}
	if e := C.FT_Load_Glyph(f.f, gi, flags); e != 0 {
		return nil, fmt.Errorf("freetype: load glyph: error %d", int(e))
	}
	return C.slot(f.f), nil
}

func (f *ftFace) Glyph(dot fixed.Point26_6, r rune) (image.Rectangle, image.Image, image.Point, fixed.Int26_6, bool) {
	ftMu.Lock()
	defer ftMu.Unlock()
	s, err := f.load(r, true, false)
	if err != nil {
		return image.Rectangle{}, nil, image.Point{}, 0, false
	}
	bm := s.bitmap
	w, h := int(bm.width), int(bm.rows)
	m := image.NewAlpha(image.Rect(0, 0, w, h))
	if w > 0 && h > 0 {
		pitch := int(bm.pitch)
		if bm.pixel_mode == C.FT_PIXEL_MODE_BGRA {
			// A colour glyph in the mask path: keep only its alpha.
			src := unsafe.Slice((*byte)(unsafe.Pointer(bm.buffer)), pitch*h)
			for y := 0; y < h; y++ {
				for x := 0; x < w; x++ {
					m.Pix[y*m.Stride+x] = src[y*pitch+x*4+3]
				}
			}
		} else {
			src := unsafe.Slice((*byte)(unsafe.Pointer(bm.buffer)), pitch*h)
			for y := 0; y < h; y++ {
				copy(m.Pix[y*m.Stride:y*m.Stride+w], src[y*pitch:y*pitch+w])
			}
		}
	}
	// kitty puts glyphs on whole pixels.
	x0 := dot.X.Round() + int(s.bitmap_left)
	y0 := dot.Y.Round() - int(s.bitmap_top)
	return image.Rect(x0, y0, x0+w, y0+h), m, image.Point{}, fixed.Int26_6(s.advance.x), true
}

func (f *ftFace) GlyphBounds(r rune) (fixed.Rectangle26_6, fixed.Int26_6, bool) {
	ftMu.Lock()
	defer ftMu.Unlock()
	s, err := f.load(r, false, false)
	if err != nil {
		return fixed.Rectangle26_6{}, 0, false
	}
	mt := s.metrics
	minX := fixed.Int26_6(mt.horiBearingX)
	minY := -fixed.Int26_6(mt.horiBearingY)
	return fixed.Rectangle26_6{
		Min: fixed.Point26_6{X: minX, Y: minY},
		Max: fixed.Point26_6{X: minX + fixed.Int26_6(mt.width), Y: minY + fixed.Int26_6(mt.height)},
	}, fixed.Int26_6(s.advance.x), true
}

func (f *ftFace) GlyphAdvance(r rune) (fixed.Int26_6, bool) {
	ftMu.Lock()
	defer ftMu.Unlock()
	s, err := f.load(r, false, false)
	if err != nil {
		return 0, false
	}
	return fixed.Int26_6(s.advance.x), true
}

func (f *ftFace) Kern(r0, r1 rune) fixed.Int26_6 { return 0 }

// Metrics gives the line height, the ascent and the descent from the
// design units of the font, without the rounding of the hinting. kitty
// calculates the cell height in the same way.
func (f *ftFace) Metrics() font.Metrics {
	ftMu.Lock()
	defer ftMu.Unlock()
	var upem, height, asc, desc C.int
	C.designMetrics(f.f, &upem, &height, &asc, &desc)
	if upem == 0 {
		m := C.sizeMetrics(f.f)
		return font.Metrics{Height: fixed.Int26_6(m.height), Ascent: fixed.Int26_6(m.ascender), Descent: -fixed.Int26_6(m.descender)}
	}
	scale := f.emPx / float64(upem) * 64
	return font.Metrics{
		Height:  fixed.Int26_6(float64(height) * scale),
		Ascent:  fixed.Int26_6(float64(asc) * scale),
		Descent: -fixed.Int26_6(float64(desc) * scale),
	}
}

// ColorGlyph renders the colour glyph of r as premultiplied RGBA. It
// fits the glyph in a box of w × h pixels, keeps the aspect ratio and
// puts the glyph in the centre. A glyph from an outline font is not
// made larger. It returns nil when the face has no colour glyph for r.
func (f *ftFace) ColorGlyph(r rune, w, h int) *image.RGBA {
	if !f.color {
		return nil
	}
	ftMu.Lock()
	defer ftMu.Unlock()
	s, err := f.load(r, true, true)
	if err != nil {
		return nil
	}
	bm := s.bitmap
	gw, gh := int(bm.width), int(bm.rows)
	if bm.pixel_mode != C.FT_PIXEL_MODE_BGRA || gw == 0 || gh == 0 {
		return nil
	}
	pitch := int(bm.pitch)
	src := unsafe.Slice((*byte)(unsafe.Pointer(bm.buffer)), pitch*gh)
	img := image.NewRGBA(image.Rect(0, 0, gw, gh))
	for y := 0; y < gh; y++ {
		for x := 0; x < gw; x++ {
			p, q := src[y*pitch+x*4:], img.Pix[y*img.Stride+x*4:]
			q[0], q[1], q[2], q[3] = p[2], p[1], p[0], p[3]
		}
	}
	scale := math.Min(float64(w)/float64(gw), float64(h)/float64(gh))
	if scale > 1 && C.scalable(f.f) != 0 {
		scale = 1
	}
	dw, dh := int(math.Round(float64(gw)*scale)), int(math.Round(float64(gh)*scale))
	if dw < 1 || dh < 1 {
		return nil
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	x0, y0 := (w-dw)/2, (h-dh)/2
	xdraw.CatmullRom.Scale(out, image.Rect(x0, y0, x0+dw, y0+dh), img, img.Bounds(), xdraw.Src, nil)
	return out
}
