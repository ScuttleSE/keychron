// Package window shows the interface in its own Wayland window, without a
// terminal. It runs the Bubble Tea model as tea.Program does, reads the
// text of each screen into a cell grid, and draws only the changed cells.
// The code comes from tuistatus (internal/window, internal/guiterm, and
// internal/cellgrid).
package window

import (
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	gioapp "gioui.org/app"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/transfer"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/ScuttleSE/keychron/internal/guiterm"
	xdraw "golang.org/x/image/draw"
)

// Overlayer is a model that shows an image as real pixels over a cell
// rectangle, for example the album cover. The cells under the image must
// be blank.
type Overlayer interface {
	CoverOverlay() (img image.Image, cells image.Rectangle, ok bool)
}

// Colorer is a model that sets the default colors of the window, for
// example after a theme change.
type Colorer interface {
	WindowColors() (fg, bg string)
}

// FontSizeMsg tells the window to use a new font size in points. A model
// returns it from a command.
type FontSizeMsg struct{ Size float64 }

// overlay is a scaled image and its pixel position relative to the grid.
type overlay struct {
	src  image.Image     // the source image, to detect a change
	cell image.Rectangle // the cell rectangle
	cw   int             // the cell size of the scaled image
	ch   int
	op   paint.ImageOp
	at   image.Point // the top-left pixel, relative to the grid
	on   bool
}

// padPt is the space around the grid in points.
const padPt = 4

// Pad gives the padding in pixels.
func Pad(dpi float64) int { return int(math.Ceil(padPt * dpi / 72)) }

// AppID is the default Wayland app_id of the window.
const AppID = "keychron"

// Options are the settings of the window.
type Options struct {
	FontFamily string
	FontSize   float64 // points
	FG, BG     string  // "#rrggbb" default colors
	BGOverride string  // a fixed background from the config; the model reads it
	Width      int     // initial width in dp
	Height     int     // initial height in dp
	FPS        int     // the maximum number of screens each second
	AppID      string  // the Wayland app_id; "" is AppID
	Title      string
}

func (o Options) colors() (fg, bg color.RGBA) {
	return Hex(o.FG, color.RGBA{0xd0, 0xd0, 0xd0, 255}), Hex(o.BG, color.RGBA{0x10, 0x10, 0x10, 255})
}

// Hex parses "#rrggbb". It returns def for other values.
func Hex(s string, def color.RGBA) color.RGBA {
	if len(s) != 7 || s[0] != '#' {
		return def
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return def
	}
	return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}
}

// Window is the interface window.
type Window struct {
	m    tea.Model
	o    Options
	msgs chan tea.Msg
	w    *gioapp.Window
	once sync.Once

	// The model goroutine owns r. The window goroutine reads the fields
	// below under mu.
	r      *guiterm.Renderer
	mu     sync.Mutex
	ops    []paint.ImageOp // the tiles; a new op uploads a tile again
	tilesX int
	cellW  int
	cellH  int
	gridW  int
	gridH  int
	bg     color.RGBA
	ready  bool
	ov     overlay // the image over the grid; the model goroutine writes it
	ovOp   paint.ImageOp
	ovAt   image.Point
	ovOn   bool
}

type sizeMsg struct {
	w, h int
	dpi  float64
}

// New makes the window for the model.
func New(m tea.Model, o Options) *Window {
	if o.FPS <= 0 {
		o.FPS = 60
	}
	if o.FontSize <= 0 {
		o.FontSize = 11
	}
	if o.FontFamily == "" {
		o.FontFamily = "monospace"
	}
	if o.Width <= 0 {
		o.Width = 1280
	}
	if o.Height <= 0 {
		o.Height = 800
	}
	if o.Title == "" {
		o.Title = "keychron"
	}
	return &Window{m: m, o: o, msgs: make(chan tea.Msg, 1024)}
}

// Send gives a message to the model, as tea.Program.Send.
func (w *Window) Send(msg tea.Msg) { w.msgs <- msg }

// Start opens the window and runs the model. It returns at once. done
// runs once with the final model when the model quits or the window
// closes. The caller must run Main on the main goroutine.
func (w *Window) Start(done func(final tea.Model, err error)) {
	gioapp.ID = AppID
	if w.o.AppID != "" {
		gioapp.ID = w.o.AppID
	}
	w.w = new(gioapp.Window)
	w.w.Option(gioapp.Title(w.o.Title), gioapp.Size(unit.Dp(w.o.Width), unit.Dp(w.o.Height)))
	finish := func(err error) {
		w.once.Do(func() { done(w.m, err) })
	}
	go w.runModel(finish)
	go func() {
		if err := w.loop(); err != nil {
			w.msgs <- quitErr{err}
			return
		}
		w.msgs <- tea.QuitMsg{}
	}()
}

// Main runs the Gio event loop. It does not return.
func Main() { gioapp.Main() }

type quitErr struct{ err error }

// runModel is the event loop of the model, as in Bubble Tea: it gives the
// messages to the model and draws a screen at most FPS times each second.
func (w *Window) runModel(finish func(error)) {
	var run func(tea.Cmd)
	run = func(c tea.Cmd) {
		if c == nil {
			return
		}
		go func() {
			msg := c()
			if b, ok := msg.(tea.BatchMsg); ok {
				for _, cc := range b {
					run(cc)
				}
				return
			}
			if msg != nil {
				w.msgs <- msg
			}
		}()
	}
	tick := time.NewTicker(time.Second / time.Duration(w.o.FPS))
	defer tick.Stop()
	dirty := false
	started := false
	var pending []tea.Msg // messages before the model has its size
	var dpi float64
	var pw, ph int // the window size in pixels
	update := func(msg tea.Msg) {
		var c tea.Cmd
		w.m, c = w.m.Update(msg)
		run(c)
	}
	fit := func() {
		pad := Pad(dpi)
		cols := max(1, (pw-2*pad)/w.r.F.CellW)
		rows := max(1, (ph-2*pad)/w.r.F.CellH)
		if cols != w.r.GridW() || rows != w.r.GridH() {
			w.r.Resize(cols, rows)
			w.mu.Lock()
			w.ops = make([]paint.ImageOp, len(w.r.Tiles))
			w.mu.Unlock()
			update(tea.WindowSizeMsg{Width: cols, Height: rows})
		}
	}
	for {
		select {
		case msg := <-w.msgs:
			switch msg := msg.(type) {
			case tea.QuitMsg:
				finish(nil)
				return
			case quitErr:
				finish(msg.err)
				return
			case sizeMsg:
				pw, ph = msg.w, msg.h
				if msg.dpi != dpi {
					dpi = msg.dpi
					if err := w.loadFonts(dpi); err != nil {
						finish(fmt.Errorf("fonts: %w", err))
						return
					}
				}
				fit()
				if !started {
					started = true
					run(w.m.Init())
					for _, p := range pending {
						update(p)
					}
					pending = nil
				}
				dirty = true
				continue
			case FontSizeMsg:
				old := w.o.FontSize
				w.o.FontSize = msg.Size
				if w.r == nil {
					continue
				}
				if err := w.loadFonts(dpi); err != nil {
					fmt.Fprintln(os.Stderr, "fonts:", err)
					w.o.FontSize = old
					continue
				}
				w.ov = overlay{}
				fit()
				dirty = true
				continue
			}
			if !started {
				pending = append(pending, msg)
				continue
			}
			update(msg)
			dirty = true
		case <-tick.C:
			if !dirty || w.r == nil {
				break
			}
			dirty = false
			if c, ok := w.m.(Colorer); ok {
				fg, bg := c.WindowColors()
				if fg != w.o.FG || bg != w.o.BG {
					w.o.FG, w.o.BG = fg, bg
					w.r.SetColors(w.o.colors())
				}
			}
			n := w.r.Frame(w.m.View())
			if w.updateOverlay() {
				n++
			}
			w.publish()
			if n > 0 {
				w.w.Invalidate()
			}
		}
	}
}

// loadFonts makes the fonts and a new renderer. The new renderer keeps
// the grid size of the old renderer.
func (w *Window) loadFonts(dpi float64) error {
	fonts, err := guiterm.NewFonts(w.o.FontFamily, w.o.FontSize, dpi)
	if err != nil {
		return err
	}
	cols, rows := 1, 1
	if w.r != nil {
		cols, rows = w.r.GridW(), w.r.GridH()
	}
	fg, bg := w.o.colors()
	w.r = guiterm.NewRenderer(fonts, cols, rows, fg, bg)
	w.mu.Lock()
	w.ops = make([]paint.ImageOp, len(w.r.Tiles))
	w.mu.Unlock()
	return nil
}

// publish gives the changed tiles to the window goroutine. A tile gets a
// copy, because the GPU upload happens later while the model goroutine
// draws the next screen.
func (w *Window) publish() {
	w.mu.Lock()
	defer w.mu.Unlock()
	for i, d := range w.r.Dirty {
		if d {
			w.ops[i] = paint.NewImageOp(cloneRGBA(w.r.Tiles[i]))
			w.r.Dirty[i] = false
		}
	}
	w.tilesX = w.r.TilesX
	w.cellW, w.cellH = w.r.F.CellW, w.r.F.CellH
	w.gridW, w.gridH = w.r.GridW(), w.r.GridH()
	w.bg = w.r.BG
	w.ovOp, w.ovAt, w.ovOn = w.ov.op, w.ov.at, w.ov.on
	w.ready = true
}

// updateOverlay asks the model for its image and scales it to fit the cell
// rectangle with the same aspect ratio. It scales again only when the
// image, the rectangle, or the cell size changes. It reports a change.
func (w *Window) updateOverlay() bool {
	o, ok := w.m.(Overlayer)
	if !ok {
		return false
	}
	img, cells, on := o.CoverOverlay()
	if !on || img == nil || cells.Empty() {
		changed := w.ov.on
		w.ov.on = false
		return changed
	}
	cw, ch := w.r.F.CellW, w.r.F.CellH
	if w.ov.on && w.ov.src == img && w.ov.cell == cells && w.ov.cw == cw && w.ov.ch == ch {
		return false
	}
	bw, bh := cells.Dx()*cw, cells.Dy()*ch
	sb := img.Bounds()
	if sb.Dx() < 1 || sb.Dy() < 1 {
		return false
	}
	s := math.Min(float64(bw)/float64(sb.Dx()), float64(bh)/float64(sb.Dy()))
	pw, ph := max(1, int(float64(sb.Dx())*s)), max(1, int(float64(sb.Dy())*s))
	dst := image.NewRGBA(image.Rect(0, 0, pw, ph))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, sb, xdraw.Src, nil)
	w.ov = overlay{
		src: img, cell: cells, cw: cw, ch: ch,
		op: paint.NewImageOp(dst),
		at: image.Pt(cells.Min.X*cw+(bw-pw)/2, cells.Min.Y*ch+(bh-ph)/2),
		on: true,
	}
	return true
}

func cloneRGBA(src *image.RGBA) *image.RGBA {
	dst := &image.RGBA{Pix: make([]byte, len(src.Pix)), Stride: src.Stride, Rect: src.Rect}
	copy(dst.Pix, src.Pix)
	return dst
}

// loop is the event loop of the window. It returns when the window closes.
func (w *Window) loop() error {
	var ops op.Ops
	tag := new(int)
	var size image.Point
	var dpi float64
	var origin image.Point
	var cw, ch int
	for {
		switch e := w.w.Event().(type) {
		case gioapp.DestroyEvent:
			if e.Err != nil {
				fmt.Fprintln(os.Stderr, "window:", e.Err)
			}
			return e.Err
		case gioapp.FrameEvent:
			gtx := gioapp.NewContext(&ops, e)
			if d := 96 * float64(e.Metric.PxPerDp); e.Size != size || d != dpi {
				size, dpi = e.Size, d
				w.msgs <- sizeMsg{w: size.X, h: size.Y, dpi: dpi}
			}
			for {
				ev, ok := gtx.Event(
					key.FocusFilter{Target: tag},
					key.Filter{Focus: tag, Optional: key.ModShift | key.ModCtrl | key.ModAlt | key.ModSuper},
					key.Filter{Focus: tag, Name: key.NameTab, Optional: key.ModShift | key.ModCtrl | key.ModAlt},
					pointer.Filter{Target: tag, Kinds: pointer.Press | pointer.Scroll,
						ScrollY: pointer.ScrollRange{Min: -1000, Max: 1000}},
					transfer.TargetFilter{Target: tag, Type: "application/text"},
				)
				if !ok {
					break
				}
				// Ctrl+V and Ctrl+Shift+V paste from the clipboard.
				if ke, ok := ev.(key.Event); ok && ke.State == key.Press && isPaste(ke) {
					gtx.Execute(clipboard.ReadCmd{Tag: tag})
					continue
				}
				if de, ok := ev.(transfer.DataEvent); ok {
					if msg := pasteMsg(de); msg != nil {
						w.msgs <- msg
					}
					continue
				}
				for _, msg := range convert(ev, cw, ch, origin) {
					w.msgs <- msg
				}
			}
			w.mu.Lock()
			if w.ready {
				cw, ch = w.cellW, w.cellH
				pad := Pad(dpi)
				origin = image.Pt(pad+(size.X-2*pad-w.gridW*cw)/2, pad+(size.Y-2*pad-w.gridH*ch)/2)
				paint.Fill(gtx.Ops, color.NRGBA(w.bg))
				grid := clip.Rect(image.Rectangle{Min: origin, Max: origin.Add(image.Pt(w.gridW*cw, w.gridH*ch))}).Push(gtx.Ops)
				for i, im := range w.ops {
					if im.Size() == (image.Point{}) {
						continue
					}
					tx, ty := i%w.tilesX, i/w.tilesX
					st := op.Offset(origin.Add(image.Pt(tx*guiterm.TileW*cw, ty*guiterm.TileH*ch))).Push(gtx.Ops)
					im.Filter = paint.FilterNearest
					im.Add(gtx.Ops)
					paint.PaintOp{}.Add(gtx.Ops)
					st.Pop()
				}
				if w.ovOn {
					st := op.Offset(origin.Add(w.ovAt)).Push(gtx.Ops)
					w.ovOp.Filter = paint.FilterLinear
					w.ovOp.Add(gtx.Ops)
					paint.PaintOp{}.Add(gtx.Ops)
					st.Pop()
				}
				grid.Pop()
			}
			w.mu.Unlock()
			area := clip.Rect(image.Rectangle{Max: e.Size}).Push(gtx.Ops)
			event.Op(gtx.Ops, tag)
			key.InputHintOp{Tag: tag, Hint: key.HintAny}.Add(gtx.Ops)
			area.Pop()
			gtx.Execute(key.FocusCmd{Tag: tag})
			e.Frame(gtx.Ops)
		}
	}
}

func isPaste(e key.Event) bool {
	return e.Modifiers.Contain(key.ModCtrl) && strings.EqualFold(string(e.Name), "V")
}

// pasteMsg turns clipboard data into one key message with all the text,
// as a terminal's bracketed paste does.
func pasteMsg(de transfer.DataEvent) tea.Msg {
	rc := de.Open()
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, 1<<20))
	if err != nil || len(data) == 0 {
		return nil
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text), Paste: true}
}

func convert(ev event.Event, cw, ch int, origin image.Point) []tea.Msg {
	switch e := ev.(type) {
	case key.Event:
		if e.State != key.Press {
			return nil
		}
		if msg := keyMsg(e); msg != nil {
			return []tea.Msg{msg}
		}
	case key.EditEvent:
		return textMsg(e.Text)
	case pointer.Event:
		if cw == 0 || ch == 0 {
			return nil
		}
		x, y := (int(e.Position.X)-origin.X)/cw, (int(e.Position.Y)-origin.Y)/ch
		mm := tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionPress,
			Shift: e.Modifiers.Contain(key.ModShift), Ctrl: e.Modifiers.Contain(key.ModCtrl),
			Alt: e.Modifiers.Contain(key.ModAlt)}
		switch {
		case e.Kind == pointer.Scroll && e.Scroll.Y < 0:
			mm.Button = tea.MouseButtonWheelUp
		case e.Kind == pointer.Scroll && e.Scroll.Y > 0:
			mm.Button = tea.MouseButtonWheelDown
		case e.Kind == pointer.Press && e.Buttons.Contain(pointer.ButtonSecondary):
			mm.Button = tea.MouseButtonRight
		case e.Kind == pointer.Press && e.Buttons.Contain(pointer.ButtonTertiary):
			mm.Button = tea.MouseButtonMiddle
		case e.Kind == pointer.Press:
			mm.Button = tea.MouseButtonLeft
		default:
			return nil
		}
		return []tea.Msg{mm}
	}
	return nil
}
