// Package tui implements the interactive terminal UI.
package tui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/ScuttleSE/keychron/internal/board"
	"github.com/ScuttleSE/keychron/internal/color"
	"github.com/ScuttleSE/keychron/internal/config"
	"github.com/ScuttleSE/keychron/internal/diff"
	"github.com/ScuttleSE/keychron/internal/firmware"
	"github.com/ScuttleSE/keychron/internal/keycode"
	"github.com/ScuttleSE/keychron/internal/layout"
	"github.com/ScuttleSE/keychron/internal/macro"
	"github.com/ScuttleSE/keychron/internal/via"
	"github.com/ScuttleSE/keychron/internal/window"
)

// Grid scale: characters per key unit horizontally, lines per unit vertically.
const (
	unitX = 6
	unitY = 3
)

// knobMatrix is the matrix position of the knob press on the Q3.
var knobMatrix = [2]int{0, 13}

type cellStyle int

const (
	stNone cellStyle = iota
	stBorder
	stLabel
	stDim
	stSelBorder
	stSelLabel
	stKnob
	stNote
)

var styles = map[cellStyle]lipgloss.Style{
	stNone:      lipgloss.NewStyle(),
	stBorder:    lipgloss.NewStyle().Foreground(lipgloss.Color("244")),
	stLabel:     lipgloss.NewStyle().Foreground(lipgloss.Color("252")).Bold(true),
	stDim:       lipgloss.NewStyle().Foreground(lipgloss.Color("240")),
	stSelBorder: lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Bold(true),
	stSelLabel:  lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Bold(true),
	stKnob:      lipgloss.NewStyle().Foreground(lipgloss.Color("75")),
	stNote:      lipgloss.NewStyle().Foreground(lipgloss.Color("143")),
}

var (
	titleStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("214"))
	tabStyle    = lipgloss.NewStyle().Padding(0, 1).Foreground(lipgloss.Color("244"))
	tabActive   = lipgloss.NewStyle().Padding(0, 1).Bold(true).Foreground(lipgloss.Color("0")).Background(lipgloss.Color("214"))
	helpStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	detailKey   = lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Width(12)
	detailValue = lipgloss.NewStyle().Foreground(lipgloss.Color("252"))
)

// Model is the Bubble Tea model for the layer viewer and editor.
type Model struct {
	cfg    *config.Config
	lay    *layout.Layout
	path   string
	layer  int
	sel    int
	width  int
	height int

	wiz         *wizard
	defLabels   []string
	target      target
	undo        []edit
	savedLen    int // len(undo) at the last save; -1 if that state is gone
	dirty       bool
	confirmQuit bool
	status      string
	pushing     bool

	z        *zones
	keyRects []rect // board position of each key, in board lines
	boardTop int    // screen line where the board starts

	// Push sends the config to the keyboard; replaceable in tests.
	Push func(*config.Config, *layout.Layout) (board.Result, error)
}

type pushDone struct {
	res board.Result
	err error
}

func pushToBoard(c *config.Config, lay *layout.Layout) (board.Result, error) {
	d, err := via.Open()
	if err != nil {
		return board.Result{}, err
	}
	defer d.Close()
	return board.Push(d, lay, c)
}

// target is what the open picker edits.
type target int

const (
	targetKey target = iota
	targetCCW
	targetCW
	targetRGB
	targetNone // the wizard already applied its change
)

// edit records one change for undo. Layer operations store a snapshot
// of the whole config instead.
type edit struct {
	layer, key int
	target     target
	old        string
	snapshot   *config.Config
}

// New creates a viewer for cfg, loaded from path.
func New(cfg *config.Config, path string) (*Model, error) {
	lay, err := cfg.Layout()
	if err != nil {
		return nil, err
	}
	return &Model{cfg: cfg, lay: lay, path: path, Push: pushToBoard, z: newZones()}, nil
}

// Run starts the TUI in the terminal, with mouse support.
func Run(cfg *config.Config, path string) error {
	m, err := New(cfg, path)
	if err != nil {
		return err
	}
	_, err = tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion()).Run()
	return err
}

// RunWindow runs the TUI in its own window. The caller must run
// window.Main on the main goroutine; RunWindow returns when the window
// closes or the model quits.
func RunWindow(cfg *config.Config, path string, o window.Options) error {
	m, err := New(cfg, path)
	if err != nil {
		return err
	}
	done := make(chan error, 1)
	window.New(m, o).Start(func(_ tea.Model, err error) { done <- err })
	return <-done
}

func (m *Model) Init() tea.Cmd { return nil }

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case pushDone:
		m.pushing = false
		if msg.err != nil {
			m.status = "push failed: " + msg.err.Error()
		} else {
			m.status = "push: " + msg.res.String()
			if need, why := firmware.NeedsFlash(m.cfg.FirmwareOnly(), m.cfg.UsesFirmwareFeatures()); need {
				m.status += " · warning: " + why
			}
		}
	case tea.MouseMsg:
		return m.mouse(msg)
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyMsg:
		if m.wiz != nil {
			if m.wiz.update(msg) {
				if m.wiz.finished {
					m.apply(m.target, m.wiz.result)
				}
				m.wiz = nil
			}
			return m, nil
		}
		key := msg.String()
		if m.confirmQuit {
			m.confirmQuit = false
			if key == "y" || key == "q" {
				return m, tea.Quit
			}
			m.status = ""
			return m, nil
		}
		m.status = ""
		switch key {
		case "q", "ctrl+c", "esc":
			if m.dirty {
				m.confirmQuit = true
				m.status = "Unsaved changes. Quit anyway? (y/n)"
				return m, nil
			}
			return m, tea.Quit
		case "enter":
			m.open(targetKey)
		case "c":
			m.target = targetRGB
			m.wiz = m.newRGBWizard()
		case "A":
			m.target = targetNone
			m.wiz = m.newAddLayerWizard()
		case "R":
			m.target = targetNone
			m.wiz = m.newRenameWizard()
		case "D":
			m.target = targetNone
			m.wiz = m.newDeleteWizard()
		case "[":
			m.moveLayer(-1)
		case "]":
			m.moveLayer(1)
		case "<", ",":
			m.open(targetCCW)
		case ">", ".":
			m.open(targetCW)
		case "delete", "backspace":
			m.apply(targetKey, "_______")
		case "x":
			m.apply(targetKey, "KC_NO")
		case "u":
			m.undoLast()
		case "p":
			if m.pushing {
				return m, nil
			}
			if err := m.cfg.Validate(); err != nil {
				m.status = "cannot push: " + err.Error()
				return m, nil
			}
			m.pushing = true
			m.status = "pushing to the keyboard…"
			snapshot := *m.cfg
			snapshot.Macros = append([]config.Macro(nil), m.cfg.Macros...)
			snapshot.Layers = make([]config.Layer, len(m.cfg.Layers))
			for i, l := range m.cfg.Layers {
				l.Keys = append([][]string(nil), l.Keys...)
				for r := range l.Keys {
					l.Keys[r] = append([]string(nil), l.Keys[r]...)
				}
				l.Encoder = append([]config.Encoder(nil), l.Encoder...)
				snapshot.Layers[i] = l
			}
			push, lay := m.Push, m.lay
			return m, func() tea.Msg {
				res, err := push(&snapshot, lay)
				return pushDone{res, err}
			}
		case "s":
			if err := m.cfg.Save(m.path); err != nil {
				m.status = "save failed: " + err.Error()
			} else {
				m.dirty = false
				m.savedLen = len(m.undo)
				m.status = "saved " + m.path
			}
		case "left", "h":
			m.move(-1, 0)
		case "right", "l":
			m.move(1, 0)
		case "up", "k":
			m.move(0, -1)
		case "down", "j":
			m.move(0, 1)
		case "tab":
			m.layer = (m.layer + 1) % len(m.cfg.Layers)
		case "shift+tab":
			m.layer = (m.layer + len(m.cfg.Layers) - 1) % len(m.cfg.Layers)
		default:
			if s := msg.String(); len(s) == 1 && s[0] >= '1' && s[0] <= '9' {
				if n := int(s[0] - '1'); n < len(m.cfg.Layers) {
					m.layer = n
				}
			}
		}
	}
	return m, nil
}

func (m *Model) current(t target) string {
	ly := m.cfg.Layers[m.layer]
	switch t {
	case targetCCW:
		if len(ly.Encoder) > 0 {
			return ly.Encoder[0].CCW
		}
		return "KC_NO"
	case targetCW:
		if len(ly.Encoder) > 0 {
			return ly.Encoder[0].CW
		}
		return "KC_NO"
	}
	return ly.Flat()[m.sel]
}

func (m *Model) open(t target) {
	m.target = t
	m.wiz = m.newWizard(t)
}

// defaultLabels names physical keys after Keychron's default Windows layer.
func (m *Model) defaultLabels() []string {
	if m.defLabels == nil {
		def := config.Default()
		if def.Keyboard == m.cfg.Keyboard {
			ctx := def.Context()
			for _, kc := range def.Layers[2].Flat() {
				code, _ := keycode.Encode(kc, ctx)
				m.defLabels = append(m.defLabels, keycode.KeyDescription(code))
			}
		}
	}
	return m.defLabels
}

// set writes v to target t at the current layer and key, returning the old value.
func (m *Model) set(layer, key int, t target, v string) string {
	ly := &m.cfg.Layers[layer]
	if t == targetRGB {
		old := rgbText(ly.RGB)
		ly.RGB = rgbFromText(v)
		return old
	}
	if t == targetKey {
		return ly.Set(key, v)
	}
	if len(ly.Encoder) == 0 {
		ly.Encoder = []config.Encoder{{CCW: "KC_NO", CW: "KC_NO"}}
	}
	e := &ly.Encoder[0]
	if t == targetCCW {
		old := e.CCW
		e.CCW = v
		return old
	}
	old := e.CW
	e.CW = v
	return old
}

func (m *Model) apply(t target, v string) {
	if t == targetNone {
		return
	}
	if t == targetRGB {
		m.applyRGB(v)
		return
	}
	if m.current(t) == v {
		return
	}
	old := m.set(m.layer, m.sel, t, v)
	if len(m.undo) < m.savedLen {
		m.savedLen = -1
	}
	m.undo = append(m.undo, edit{layer: m.layer, key: m.sel, target: t, old: old})
	m.dirty = len(m.undo) != m.savedLen
}

// rgbText encodes a layer's lighting as color|keys|others ("" for none).
func rgbText(r *config.LayerRGB) string {
	if r == nil {
		return ""
	}
	return r.Color + "|" + r.Keys + "|" + r.Others
}

func rgbFromText(s string) *config.LayerRGB {
	if s == "" {
		return nil
	}
	p := strings.SplitN(s+"||", "|", 3)
	return &config.LayerRGB{Color: p[0], Keys: p[1], Others: strings.TrimSuffix(p[2], "||")}
}

func (m *Model) applyRGB(v string) {
	ly := &m.cfg.Layers[m.layer]
	old := rgbText(ly.RGB)
	if old == v {
		return
	}
	ly.RGB = rgbFromText(v)
	if len(m.undo) < m.savedLen {
		m.savedLen = -1
	}
	m.undo = append(m.undo, edit{layer: m.layer, key: m.sel, target: targetRGB, old: old})
	m.dirty = len(m.undo) != m.savedLen
	m.status = "layer lighting is part of the firmware: flash to see it"
}

func (m *Model) undoLast() {
	if len(m.undo) == 0 {
		m.status = "nothing to undo"
		return
	}
	e := m.undo[len(m.undo)-1]
	m.undo = m.undo[:len(m.undo)-1]
	if e.snapshot != nil {
		m.cfg = e.snapshot
	} else {
		m.set(e.layer, e.key, e.target, e.old)
	}
	m.layer, m.sel = min(e.layer, len(m.cfg.Layers)-1), e.key
	m.dirty = len(m.undo) != m.savedLen
	m.status = "undone"
}

func center(k layout.Key) (float64, float64) {
	return k.X + k.W/2, k.Y + k.H/2
}

// move selects the nearest key in direction (dx, dy).
func (m *Model) move(dx, dy float64) {
	cx, cy := center(m.lay.Keys[m.sel])
	best, bestScore := -1, math.Inf(1)
	for i, k := range m.lay.Keys {
		if i == m.sel {
			continue
		}
		x, y := center(k)
		along := (x-cx)*dx + (y-cy)*dy
		// Sideways distance from the current center to the key's extent, so
		// tall or wide keys count as in line when they overlap it.
		perp := gap(cy, k.Y, k.Y+k.H)
		if dy != 0 {
			perp = gap(cx, k.X, k.X+k.W)
		}
		if along < 0.3 {
			continue
		}
		// Prefer keys in a straight line; vertical moves tolerate more drift.
		w := 3.0
		if dy != 0 {
			w = 1.5
		}
		if s := along + w*perp; s < bestScore {
			best, bestScore = i, s
		}
	}
	if best >= 0 {
		m.sel = best
	}
}

func gap(v, lo, hi float64) float64 {
	switch {
	case v < lo:
		return lo - v
	case v > hi:
		return v - hi
	}
	return 0
}

// baseOf returns the base layer used for transparent fall-through: the
// nearest layer at or below l whose name ends in "base", or 0.
func (m *Model) baseOf(l int) int {
	for i := l; i >= 0; i-- {
		if strings.HasSuffix(m.cfg.Layers[i].Name, "base") {
			return i
		}
	}
	return 0
}

type cell struct {
	r  rune
	st cellStyle
}

func (m *Model) renderBoard() string {
	cols, lines := 0, 0
	for _, k := range m.lay.Keys {
		cols = max(cols, int(math.Round((k.X+k.W)*unitX)))
		lines = max(lines, int(math.Round((k.Y+k.H)*unitY)))
	}
	grid := make([][]cell, lines)
	for i := range grid {
		grid[i] = make([]cell, cols)
		for j := range grid[i] {
			grid[i][j] = cell{' ', stNone}
		}
	}
	flat := m.cfg.Layers[m.layer].Flat()
	base := m.baseOf(m.layer)
	for i, k := range m.lay.Keys {
		x0, y0 := int(math.Round(k.X*unitX)), int(math.Round(k.Y*unitY))
		w := int(math.Round((k.X+k.W)*unitX)) - x0
		h := int(math.Round((k.Y+k.H)*unitY)) - y0
		if len(m.keyRects) != len(m.lay.Keys) {
			m.keyRects = make([]rect, len(m.lay.Keys))
		}
		m.keyRects[i] = rect{x0, y0, x0 + w - 1, y0 + h - 1}
		knob := k.Matrix == knobMatrix
		bst, lst := stBorder, stLabel
		if knob {
			bst = stKnob
		}
		kc := flat[i]
		if config.IsTransparent(kc) {
			kc, _ = m.cfg.Resolve(m.layer, base, i)
			lst = stDim
		}
		nst := stNote
		if i == m.sel {
			bst, lst, nst = stSelBorder, stSelLabel, stSelLabel
		}
		tl, tr, bl, br := '┌', '┐', '└', '┘'
		if knob {
			tl, tr, bl, br = '╭', '╮', '╰', '╯'
		}
		for x := x0; x < x0+w; x++ {
			grid[y0][x] = cell{'─', bst}
			grid[y0+h-1][x] = cell{'─', bst}
		}
		for y := y0; y < y0+h; y++ {
			grid[y][x0] = cell{'│', bst}
			grid[y][x0+w-1] = cell{'│', bst}
		}
		grid[y0][x0], grid[y0][x0+w-1] = cell{tl, bst}, cell{tr, bst}
		grid[y0+h-1][x0], grid[y0+h-1][x0+w-1] = cell{bl, bst}, cell{br, bst}
		var labelText, noteText string
		if a, err := keycode.AnalyzeExpr(kc, m.ctx()); err == nil {
			labelText, noteText = a.Keycap(m.ctx(), w-2)
		} else {
			labelText = keycode.Label(kc, w-2)
		}
		label := []rune(labelText)
		ly := y0 + (h-1)/2
		lx := x0 + 1 + (w-2-len(label))/2
		for j, r := range label {
			grid[ly][lx+j] = cell{r, lst}
		}
		// What holding does goes in the top edge.
		for j, r := range []rune(noteText) {
			grid[y0][x0+1+j] = cell{r, nst}
		}
	}
	var b strings.Builder
	for _, row := range grid {
		var run strings.Builder
		cur := stNone
		flush := func() {
			b.WriteString(styles[cur].Render(run.String()))
			run.Reset()
		}
		for _, c := range row {
			if c.st != cur {
				flush()
				cur = c.st
			}
			run.WriteRune(c.r)
		}
		flush()
		b.WriteByte('\n')
	}
	return b.String()
}

func (m *Model) ctx() keycode.Context {
	ctx := m.cfg.Context()
	ctx.Macros, ctx.TapDances = 32, 256
	return ctx
}

// describe returns a plain-language description of a keycode expression.
func (m *Model) describe(kc string) string {
	a, err := keycode.AnalyzeExpr(kc, m.ctx())
	if err != nil {
		return kc
	}
	d := a.Describe(m.ctx())
	if a.Kind == keycode.KindMacro && a.N < len(m.cfg.Macros) {
		d += ": " + macro.Describe(m.cfg.Macros[a.N].Steps)
	}
	if a.Kind == keycode.KindTapDance && a.N < len(m.cfg.TapDances) {
		d += ": " + diff.DescribeTapDance(m.cfg.TapDances[a.N], m.ctx())
	}
	return d
}

func (m *Model) renderDetails() string {
	k := m.lay.Keys[m.sel]
	ly := m.cfg.Layers[m.layer]
	kc := ly.Flat()[m.sel]
	row := func(name, val string) string {
		return detailKey.Render(name) + detailValue.Render(val) + "\n"
	}
	var b strings.Builder
	b.WriteString(row("does", m.describe(kc)))
	if config.IsTransparent(kc) {
		eff, from := m.cfg.Resolve(m.layer, m.baseOf(m.layer), m.sel)
		b.WriteString(row("from below", fmt.Sprintf("%s (layer %s)", m.describe(eff), m.cfg.Layers[from].Name)))
	}
	if k.Matrix == knobMatrix {
		for i, e := range ly.Encoder {
			b.WriteString(row(fmt.Sprintf("knob %d", i), fmt.Sprintf("↺ %s   ↻ %s", m.describe(e.CCW), m.describe(e.CW))))
		}
	}
	b.WriteString(helpStyle.Render(fmt.Sprintf("QMK: %s · matrix %d,%d", kc, k.Matrix[0], k.Matrix[1])) + "\n")
	return b.String()
}

var toolbar = [][][2]string{
	{{"enter", "enter Edit key"}, {"<", "< Knob ↺"}, {">", "> Knob ↻"}, {"delete", "del Same as below"}, {"x", "x Disable"}, {"c", "c Layer colour"}},
	{{"A", "A Add layer"}, {"R", "R Rename"}, {"D", "D Delete"}, {"[", "[ Move left"}, {"]", "] Move right"}, {"u", "u Undo"}, {"s", "s Save"}, {"p", "p Push"}, {"q", "q Quit"}},
}

func (m *Model) View() string { return m.z.scan(m.view()) }

func (m *Model) view() string {
	var tabs []string
	for i, l := range m.cfg.Layers {
		st := tabStyle
		if i == m.layer {
			st = tabActive
		}
		label := fmt.Sprintf("%d %s", i+1, l.Name)
		tab := st.Render(label)
		if l.RGB != nil {
			if c, err := color.Parse(l.RGB.Color); err == nil {
				tab += lipgloss.NewStyle().Foreground(lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B))).Render("●")
			}
		}
		tabs = append(tabs, m.z.mark(fmt.Sprintf("tab:%d", i), tab))
	}
	name := m.path
	if m.dirty {
		name += " [modified]"
	}
	header := titleStyle.Render("keychron") + "  " + helpStyle.Render(name) + "\n\n" +
		lipgloss.JoinHorizontal(lipgloss.Top, tabs...) + "\n\n"
	m.boardTop = strings.Count(header, "\n")
	board := m.renderBoard()
	if w := lipgloss.Width(board); m.width > 0 && m.width < w {
		return header + fmt.Sprintf("Window too narrow: need %d columns, have %d.\n", w, m.width)
	}
	var help strings.Builder
	help.WriteString(helpStyle.Render("click a key to select it, click it again (or right-click) to edit · scroll or tab/1-9 switches layer · ←↑↓→ move") + "\n")
	for _, row := range toolbar {
		for i, b := range row {
			if i > 0 {
				help.WriteString(" ")
			}
			help.WriteString(button(m.z, "btn:"+b[0], b[1]))
		}
		help.WriteString("\n")
	}
	bottom := m.renderDetails()
	if m.wiz != nil {
		bottom = m.wiz.view(m.z) + "\n"
	}
	status := ""
	if m.status != "" {
		status = "\n" + titleStyle.Render(m.status)
		if m.confirmQuit {
			status += " " + button(m.z, "btn:y", "y Quit") + " " + button(m.z, "btn:n", "n Stay")
		}
	}
	return header + board + "\n" + bottom + "\n" + strings.TrimRight(help.String(), "\n") + status
}

// keyFor makes the key message that a key name stands for.
func keyFor(name string) tea.KeyMsg {
	switch name {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "delete":
		return tea.KeyMsg{Type: tea.KeyDelete}
	case "up":
		return tea.KeyMsg{Type: tea.KeyUp}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case "shift+tab":
		return tea.KeyMsg{Type: tea.KeyShiftTab}
	case "ctrl+r":
		return tea.KeyMsg{Type: tea.KeyCtrlR}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(name)}
}

// mouse handles clicks and the scroll wheel by turning them into the
// same key presses the keyboard would send.
func (m *Model) mouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if msg.Action != tea.MouseActionPress {
		return m, nil
	}
	switch msg.Button {
	case tea.MouseButtonWheelUp, tea.MouseButtonWheelDown:
		up := msg.Button == tea.MouseButtonWheelUp
		if m.wiz != nil {
			if up {
				return m.Update(keyFor("up"))
			}
			return m.Update(keyFor("down"))
		}
		if up {
			return m.Update(keyFor("shift+tab"))
		}
		return m.Update(keyFor("tab"))
	case tea.MouseButtonLeft, tea.MouseButtonRight:
	default:
		return m, nil
	}
	id := m.z.at(msg.X, msg.Y)
	kind, arg, _ := strings.Cut(id, ":")
	n, _ := strconv.Atoi(arg)
	switch kind {
	case "btn":
		return m.Update(keyFor(arg))
	case "w":
		key := map[string]string{"ok": "enter", "back": "esc", "yes": "y", "no": "n", "capture": "ctrl+r"}[arg]
		return m.Update(keyFor(key))
	case "tab":
		if m.wiz == nil {
			m.layer = n
		}
		return m, nil
	case "item":
		if m.wiz != nil {
			switch st := m.wiz.top().(type) {
			case *listStep:
				if st.click(n) {
					return m.Update(keyFor("enter"))
				}
			case *macroEditor:
				st.click(n)
			}
		}
		return m, nil
	case "mod":
		if m.wiz != nil {
			if p, ok := m.wiz.top().(*modsStep); ok {
				p.click(n)
			}
		}
		return m, nil
	}
	if m.wiz != nil {
		return m, nil
	}
	// The board: find the key under the pointer.
	x, y := msg.X, msg.Y-m.boardTop
	for i, r := range m.keyRects {
		if x >= r.x0 && x <= r.x1 && y >= r.y0 && y <= r.y1 {
			again := i == m.sel
			m.sel = i
			m.status = ""
			if again || msg.Button == tea.MouseButtonRight {
				m.open(targetKey)
			}
			return m, nil
		}
	}
	return m, nil
}
