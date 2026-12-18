package tui

import (
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/ScuttleSE/keychron/internal/board"
	"github.com/ScuttleSE/keychron/internal/config"
	"github.com/ScuttleSE/keychron/internal/layout"
	"github.com/ScuttleSE/keychron/internal/macro"
)

func newModel(t *testing.T) *Model {
	t.Helper()
	m, err := New(config.Default(), "keyboard.yaml")
	if err != nil {
		t.Fatal(err)
	}
	m.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
	return m
}

func press(m *Model, keys ...string) {
	for _, k := range keys {
		var msg tea.KeyMsg
		switch k {
		case "right":
			msg = tea.KeyMsg{Type: tea.KeyRight}
		case "left":
			msg = tea.KeyMsg{Type: tea.KeyLeft}
		case "down":
			msg = tea.KeyMsg{Type: tea.KeyDown}
		case "up":
			msg = tea.KeyMsg{Type: tea.KeyUp}
		case "tab":
			msg = tea.KeyMsg{Type: tea.KeyTab}
		default:
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		}
		m.Update(msg)
	}
}

func TestNavigation(t *testing.T) {
	m := newModel(t)
	flat := func() string { return m.cfg.Layers[m.layer].Flat()[m.sel] }
	press(m, "down", "down")
	if got := flat(); got != "KC_TAB" {
		t.Fatalf("after down down: %s, want KC_TAB", got)
	}
	press(m, "down", "right")
	if got := flat(); got != "KC_A" {
		t.Fatalf("got %s, want KC_A", got)
	}
	// ISO Enter is reachable from ] and from #.
	m.sel = 0
	press(m, "down", "down")
	for range 13 {
		press(m, "right")
	}
	if got := flat(); got != "KC_ENT" {
		t.Fatalf("got %s, want KC_ENT", got)
	}
}

func TestViewLayers(t *testing.T) {
	m := newModel(t)
	v := m.View()
	for _, s := range []string{"mac_base", "Esc", "Enter", "╭"} {
		if !strings.Contains(v, s) {
			t.Errorf("view missing %q", s)
		}
	}
	press(m, "2")
	if m.layer != 1 {
		t.Fatalf("layer = %d, want 1", m.layer)
	}
	// Transparent key on the fn layer shows the base key and its source.
	m.sel = 17 // KC_GRV row
	if d := m.renderDetails(); !strings.Contains(d, "(layer mac_base)") {
		t.Errorf("details = %q", d)
	}
	press(m, "tab", "tab", "tab")
	if m.layer != 0 {
		t.Fatalf("tab wrap: layer = %d", m.layer)
	}
	if testing.Verbose() {
		t.Log("\n" + m.View())
	}
}

func typeText(m *Model, s string) {
	for _, r := range s {
		if r == ' ' {
			m.Update(tea.KeyMsg{Type: tea.KeySpace})
			continue
		}
		m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
}

func enter(m *Model) { m.Update(tea.KeyMsg{Type: tea.KeyEnter}) }

func esc(m *Model) { m.Update(tea.KeyMsg{Type: tea.KeyEsc}) }

// choose opens the editor on the selected key and picks a kind by search.
func choose(m *Model, kind string) {
	enter(m)
	typeText(m, kind)
	enter(m)
}

func TestEditSaveUndo(t *testing.T) {
	path := t.TempDir() + "/keyboard.yaml"
	m := newModel(t)
	m.path = path
	m.sel = 50
	if got := m.current(targetKey); got != "KC_CAPS" {
		t.Fatalf("sel 50 = %s, want KC_CAPS", got)
	}
	// Normal key by search.
	choose(m, "normal")
	typeText(m, "esc")
	enter(m)
	if got := m.current(targetKey); got != "KC_ESC" {
		t.Fatalf("normal key: %s", got)
	}
	if !m.dirty || !strings.Contains(m.View(), "[modified]") {
		t.Fatal("want modified")
	}
	// Tap Esc, hold Ctrl.
	choose(m, "hold for a modifier")
	typeText(m, "esc")
	enter(m)
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("c")})
	enter(m)
	if got := m.current(targetKey); got != "LCTL_T(KC_ESC)" {
		t.Fatalf("mod-tap: %s", got)
	}
	if v := m.View(); !strings.Contains(v, "Tap: Esc · Hold: Ctrl") || !strings.Contains(v, "Ctl") {
		t.Errorf("view does not describe the mod-tap:\n%s", v)
	}
	// Shortcut Ctrl+Shift+T.
	choose(m, "shortcut")
	typeText(m, "cs") // toggles: ctrl already on from current, so c turns it off
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("c")})
	enter(m)
	typeText(m, "t")
	enter(m)
	if got := m.current(targetKey); got != "LCTL(LSFT(KC_T))" {
		t.Fatalf("shortcut: %s", got)
	}
	// Shortcut with no key: Hyper (ctrl and shift are on from current).
	choose(m, "shortcut")
	typeText(m, "ag")
	enter(m)
	typeText(m, "no key")
	enter(m)
	if got := m.current(targetKey); got != "KC_HYPR" {
		t.Fatalf("hyper: %s", got)
	}
	// Layer toggle.
	choose(m, "layer key")
	typeText(m, "win_fn")
	enter(m)
	typeText(m, "toggle")
	enter(m)
	if got := m.current(targetKey); got != "TG(win_fn)" {
		t.Fatalf("layer: %s", got)
	}
	// Esc goes back one step, then cancels; nothing changes.
	choose(m, "shortcut")
	esc(m)
	if m.wiz == nil {
		t.Fatal("esc on step 2 should go back, not close")
	}
	esc(m)
	if m.wiz != nil || m.current(targetKey) != "TG(win_fn)" {
		t.Fatal("cancel should close and keep the key")
	}
	// Advanced: invalid expression shows an error and stays open.
	choose(m, "qmk")
	typeText(m, "MO(nope)")
	enter(m)
	if m.wiz == nil || !strings.Contains(m.View(), "nope") {
		t.Fatal("want validation error")
	}
	esc(m)
	esc(m)
	// Knob rotation.
	press(m, ">")
	enter(m) // kind preselected: normal key
	typeText(m, "wheel_down")
	enter(m)
	if got := m.cfg.Layers[0].Encoder[0].CW; got != "MS_WHLD" {
		t.Fatalf("knob cw = %s", got)
	}
	press(m, "s")
	if m.dirty {
		t.Fatal("dirty after save")
	}
	c, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if c.Layers[0].Flat()[50] != "TG(win_fn)" || c.Layers[0].Encoder[0].CW != "MS_WHLD" {
		t.Fatalf("saved file does not contain edits: %s %s", c.Layers[0].Flat()[50], c.Layers[0].Encoder[0].CW)
	}
	press(m, "u")
	if m.cfg.Layers[0].Encoder[0].CW != "KC_VOLU" || !m.dirty {
		t.Fatal("undo of knob failed")
	}
	press(m, "u", "u", "u", "u", "u")
	if m.current(targetKey) != "KC_CAPS" {
		t.Fatalf("after undo: %s", m.current(targetKey))
	}
	press(m, "q")
	if !m.confirmQuit {
		t.Fatal("want quit confirmation")
	}
	press(m, "n")
	press(m, "right")
	m.Update(tea.KeyMsg{Type: tea.KeyDelete})
	if m.current(targetKey) != "_______" {
		t.Fatalf("delete: %s", m.current(targetKey))
	}
}

func TestCapture(t *testing.T) {
	m := newModel(t)
	m.sel = 50
	choose(m, "normal")
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
	if !strings.Contains(m.View(), "Press the key you want") {
		t.Fatal("capture prompt missing")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyF5})
	enter(m)
	if got := m.current(targetKey); got != "KC_F5" {
		t.Fatalf("captured %s, want KC_F5", got)
	}
	for _, c := range []struct {
		msg  tea.KeyMsg
		want string
	}{
		{tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("Q")}, "KC_Q"},
		{tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("!")}, "KC_1"},
		{tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(";")}, "KC_SCLN"},
		{tea.KeyMsg{Type: tea.KeyEsc}, "KC_ESC"},
		{tea.KeyMsg{Type: tea.KeyCtrlC}, "KC_C"},
		{tea.KeyMsg{Type: tea.KeySpace}, "KC_SPC"},
	} {
		if got, err := captureKey(c.msg); err != nil || got != c.want {
			t.Errorf("captureKey(%v) = %s, %v; want %s", c.msg, got, err, c.want)
		}
	}
	if _, err := captureKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("ö")}); err == nil {
		t.Error("ö should not map")
	}
}

func TestListRanking(t *testing.T) {
	l := newList("t", keyItems(false), "")
	for _, c := range []struct{ q, want string }{{"esc", "KC_ESC"}, {"a", "KC_A"}, {"vol+", "KC_VOLU"}, {"f1", "KC_F1"}, {"volume up", "KC_VOLU"}} {
		l.query = c.q
		l.filter()
		if len(l.items) == 0 || l.items[0].value != c.want {
			var got []string
			for _, it := range l.items[:min(3, len(l.items))] {
				got = append(got, it.value)
			}
			t.Errorf("query %q: first = %v, want %s", c.q, got, c.want)
		}
	}
}

func TestPush(t *testing.T) {
	m := newModel(t)
	var got *config.Config
	m.Push = func(c *config.Config, _ *layout.Layout) (board.Result, error) {
		got = c
		return board.Result{Keys: 3}, nil
	}
	m.cfg.Layers[0].Set(0, "KC_F1")
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("p")})
	if cmd == nil || !m.pushing {
		t.Fatal("want push command")
	}
	m.cfg.Layers[0].Set(0, "KC_F2") // edits after p do not affect the push
	m.Update(cmd())
	if got == nil || got.Layers[0].Flat()[0] != "KC_F1" {
		t.Fatal("push did not get a snapshot")
	}
	if m.pushing || !strings.Contains(m.status, "wrote 3") {
		t.Fatalf("status = %q", m.status)
	}
}

func TestMacroKey(t *testing.T) {
	m := newModel(t)
	m.cfg.HostLayout = "se"
	m.sel = 50
	// New macro from the key editor.
	choose(m, "macro")
	enter(m) // "+ New macro…" is selected
	typeText(m, "sig")
	enter(m)
	enter(m) // no steps yet
	if !strings.Contains(m.View(), "add at least one step") {
		t.Fatal("want empty-macro error")
	}
	press(m, "t")
	typeText(m, "Hej då")
	enter(m)
	press(m, "a")
	typeText(m, "enter")
	enter(m)
	press(m, "s")
	press(m, "c")
	enter(m)
	typeText(m, "s")
	enter(m)
	press(m, "w")
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlU})
	typeText(m, "250")
	enter(m)
	if v := m.View(); !strings.Contains(v, `1. "Hej då"`) || !strings.Contains(v, "4. wait 250ms") || !strings.Contains(v, "of 1223 bytes") {
		t.Fatalf("editor view:\n%s", v)
	}
	enter(m) // done
	if m.wiz != nil {
		t.Fatal("editor should close")
	}
	if got := m.current(targetKey); got != "MC_0" {
		t.Fatalf("key = %s", got)
	}
	want := []macro.Step{{Text: "Hej då"}, {Tap: "KC_ENT"}, {Tap: "LCTL(KC_S)"}, {Wait: 250}}
	if len(m.cfg.Macros) != 1 || m.cfg.Macros[0].Name != "sig" || !reflect.DeepEqual(m.cfg.Macros[0].Steps, want) {
		t.Fatalf("macros = %+v", m.cfg.Macros)
	}
	if err := m.cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if v := m.View(); !strings.Contains(v, `Macro sig: "Hej då", tap enter, tap ctrl+s, wait 250ms`) {
		t.Errorf("details missing macro:\n%s", v)
	}
	// Edit: rename and delete the second step; the key keeps running it.
	choose(m, "macro")
	typeText(m, "edit")
	enter(m)
	enter(m) // sig
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlU})
	typeText(m, "signature")
	enter(m)
	press(m, "down", "d")
	enter(m)
	if m.cfg.Macros[0].Name != "signature" || len(m.cfg.Macros[0].Steps) != 3 || m.current(targetKey) != "MC_0" {
		t.Fatalf("edit: %+v key %s", m.cfg.Macros, m.current(targetKey))
	}
	// Delete it from the editor: the key is disabled.
	choose(m, "macro")
	typeText(m, "edit")
	enter(m)
	enter(m)
	enter(m)
	press(m, "X")
	if len(m.cfg.Macros) != 0 || m.current(targetKey) != "KC_NO" || !strings.Contains(m.status, "deleted") {
		t.Fatalf("delete: %+v key %s status %q", m.cfg.Macros, m.current(targetKey), m.status)
	}
	// Undo brings it back.
	press(m, "u")
	if len(m.cfg.Macros) != 1 || m.current(targetKey) != "MC_0" {
		t.Fatalf("undo: %+v %s", m.cfg.Macros, m.current(targetKey))
	}
}

func TestTapDanceKey(t *testing.T) {
	m := newModel(t)
	m.sel = 50
	m.cfg.TapDances = []config.TapDance{{Name: "semi", Tap: "KC_SCLN", DoubleTap: "LSFT(KC_SCLN)"}}
	choose(m, "tap dance")
	enter(m)
	if got := m.current(targetKey); got != "TD(semi)" {
		t.Fatalf("key = %s", got)
	}
	if v := m.View(); !strings.Contains(v, "Tap dance semi: tap: ; (semicolon) · double tap: Shift+; (semicolon)") {
		t.Errorf("details missing tap dance description:\n%s", v)
	}
}

func TestLayerRGB(t *testing.T) {
	m := newModel(t)
	press(m, "4", "c")
	typeText(m, "cyan")
	enter(m)
	enter(m) // mapped keys
	typeText(m, "off")
	enter(m)
	r := m.cfg.Layers[3].RGB
	if r == nil || r.Color != "cyan" || r.Keys != "" || r.Others != "off" {
		t.Fatalf("rgb = %+v", r)
	}
	if !strings.Contains(m.View(), "●") || !strings.Contains(m.status, "flash") {
		t.Error("want colour dot and flash hint")
	}
	press(m, "c")
	typeText(m, "#ff8000")
	enter(m)
	typeText(m, "all")
	enter(m)
	enter(m)
	if r := m.cfg.Layers[3].RGB; r == nil || r.Color != "#ff8000" || r.Keys != "all" {
		t.Fatalf("hex rgb = %+v", r)
	}
	press(m, "c")
	m.Update(tea.KeyMsg{Type: tea.KeyUp})
	enter(m) // "No layer lighting" is selected first when searching nothing? go to top
	if m.cfg.Layers[3].RGB != nil {
		t.Fatalf("want lighting removed, got %+v", m.cfg.Layers[3].RGB)
	}
	press(m, "u")
	if r := m.cfg.Layers[3].RGB; r == nil || r.Color != "#ff8000" {
		t.Fatalf("undo: %+v", r)
	}
}

func layerNames(m *Model) string {
	var n []string
	for _, l := range m.cfg.Layers {
		n = append(n, l.Name)
	}
	return strings.Join(n, ",")
}

func TestLayerOps(t *testing.T) {
	m := newModel(t)
	// Add a copy of mac_fn after it, named nav.
	press(m, "2", "A")
	typeText(m, "nav")
	enter(m)
	typeText(m, "copy")
	enter(m)
	if got := layerNames(m); got != "mac_base,mac_fn,nav,win_base,win_fn" {
		t.Fatalf("after add: %s", got)
	}
	if m.layer != 2 || !strings.Contains(m.status, "flash") || !strings.Contains(m.status, "Win → nav") {
		t.Errorf("layer %d, status %q", m.layer, m.status)
	}
	// Invalid and duplicate names are rejected.
	press(m, "A")
	typeText(m, "mac_fn")
	enter(m)
	if m.wiz == nil || !strings.Contains(m.View(), "already exists") {
		t.Fatal("want duplicate-name error")
	}
	esc(m)
	// Rename nav to arrows.
	press(m, "R")
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlU})
	typeText(m, "arrows")
	enter(m)
	if !strings.Contains(layerNames(m), ",arrows,") {
		t.Fatalf("rename: %s", layerNames(m))
	}
	// Move it right, past win_base.
	press(m, "]")
	if got := layerNames(m); got != "mac_base,mac_fn,win_base,arrows,win_fn" || m.layer != 3 {
		t.Fatalf("move: %s (layer %d)", got, m.layer)
	}
	if got := m.cfg.Layers[2].Flat()[84]; got != "MO(win_fn)" {
		t.Errorf("reference after move: %s", got)
	}
	// Delete layer 0 shows the switch warning and the referring keys; n keeps it.
	press(m, "1", "D")
	v := m.View()
	if !strings.Contains(v, "Mac switch position will select mac_fn") {
		t.Errorf("missing switch warning:\n%s", v)
	}
	press(m, "n")
	if m.wiz != nil || len(m.cfg.Layers) != 5 {
		t.Fatal("n should cancel")
	}
	// Delete win_fn: the MO key on win_base is listed and disabled.
	press(m, "5", "D")
	if v := m.View(); !strings.Contains(v, "win_base row 6 key 7: Hold: layer win_fn") {
		t.Errorf("missing reference list:\n%s", v)
	}
	press(m, "y")
	if layerNames(m) != "mac_base,mac_fn,win_base,arrows" || m.cfg.Layers[2].Flat()[84] != "KC_NO" {
		t.Fatalf("delete: %s %s", layerNames(m), m.cfg.Layers[2].Flat()[84])
	}
	if err := m.cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	// Undo everything back to the default.
	for range 4 {
		press(m, "u")
	}
	if layerNames(m) != "mac_base,mac_fn,win_base,win_fn" || m.cfg.Layers[2].Flat()[84] != "MO(win_fn)" {
		t.Fatalf("undo: %s", layerNames(m))
	}
	// Deleting down to two layers warns that the Win position will not type.
	press(m, "4", "D", "y", "3", "D")
	if v := m.View(); !strings.Contains(v, "will not exist") {
		t.Errorf("missing no-layer warning:\n%s", v)
	}
}

func click(m *Model, x, y int) {
	m.Update(tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
}

// find returns the screen position of the first occurrence of s.
func find(t *testing.T, m *Model, s string) (int, int) {
	t.Helper()
	for y, line := range strings.Split(stripANSI(m.View()), "\n") {
		if x := strings.Index(line, s); x >= 0 {
			return lipglossWidth(line[:x]), y
		}
	}
	t.Fatalf("%q not on screen:\n%s", s, stripANSI(m.View()))
	return 0, 0
}

func TestMouse(t *testing.T) {
	m := newModel(t)
	m.View()
	// Click a layer tab.
	x, y := find(t, m, "3 win_base")
	click(m, x+1, y)
	if m.layer != 2 {
		t.Fatalf("tab click: layer %d", m.layer)
	}
	// Click the Caps key, then click it again to open the editor.
	x, y = find(t, m, "Caps")
	click(m, x, y)
	if m.current(targetKey) != "KC_CAPS" || m.wiz != nil {
		t.Fatalf("first click: %s, wiz %v", m.current(targetKey), m.wiz != nil)
	}
	click(m, x, y)
	if m.wiz == nil {
		t.Fatal("second click should open the editor")
	}
	// Choose "Disabled" by clicking it twice (select, then choose).
	x, y = find(t, m, "Disabled")
	click(m, x, y)
	click(m, x, y)
	if m.wiz != nil || m.current(targetKey) != "KC_NO" {
		t.Fatalf("list click: %s", m.current(targetKey))
	}
	// Toolbar buttons: undo, then wheel to the next layer.
	x, y = find(t, m, "u Undo")
	click(m, x, y)
	if m.current(targetKey) != "KC_CAPS" {
		t.Fatalf("undo button: %s", m.current(targetKey))
	}
	m.Update(tea.MouseMsg{X: 0, Y: 0, Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	if m.layer != 3 {
		t.Fatalf("wheel: layer %d", m.layer)
	}
	// Modifier checkboxes and the continue button.
	m.layer = 2
	m.Update(tea.MouseMsg{X: find2(t, m, "Caps"), Y: findY(t, m, "Caps"), Action: tea.MouseActionPress, Button: tea.MouseButtonRight})
	typeText(m, "shortcut")
	enter(m)
	x, y = find(t, m, "Shift  (s)")
	click(m, x, y)
	x, y = find(t, m, "enter continue")
	click(m, x, y)
	typeText(m, "t")
	enter(m)
	if got := m.current(targetKey); got != "LSFT(KC_T)" {
		t.Fatalf("mods by mouse: %s", got)
	}
	// Confirm dialog buttons.
	press(m, "D")
	x, y = find(t, m, "n No")
	click(m, x, y)
	if m.wiz != nil || len(m.cfg.Layers) != 4 {
		t.Fatal("No button should cancel")
	}
}

func find2(t *testing.T, m *Model, s string) int { x, _ := find(t, m, s); return x }
func findY(t *testing.T, m *Model, s string) int { _, y := find(t, m, s); return y }

func stripANSI(s string) string { return ansi.Strip(s) }

func lipglossWidth(s string) int { return ansi.StringWidth(s) }

func TestLayerLightsOff(t *testing.T) {
	m := newModel(t)
	press(m, "3", "c")
	typeText(m, "all lights off")
	enter(m)
	r := m.cfg.Layers[2].RGB
	if r == nil || r.Color != "off" || r.Keys != "all" {
		t.Fatalf("rgb = %+v", r)
	}
	if err := m.cfg.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestPasteMacroText(t *testing.T) {
	m := newModel(t)
	m.cfg.HostLayout = "se"
	m.sel = 50
	choose(m, "macro")
	enter(m)
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("sig\n"), Paste: true}) // name: newline dropped
	enter(m)
	press(m, "t")
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("Med vänliga hälsningar,\r\nScuttle\n"), Paste: true})
	if !strings.Contains(m.View(), "hälsningar,⏎Scuttle█") {
		t.Fatalf("paste not shown:\n%s", m.View())
	}
	enter(m)
	enter(m)
	if len(m.cfg.Macros) != 1 || m.cfg.Macros[0].Name != "sig" || m.cfg.Macros[0].Steps[0].Text != "Med vänliga hälsningar,\nScuttle" {
		t.Fatalf("macros = %+v", m.cfg.Macros)
	}
	if err := m.cfg.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestUnicodeToggle(t *testing.T) {
	m := newModel(t)
	m.cfg.HostLayout = "se"
	m.sel = 50
	choose(m, "macro")
	enter(m)
	typeText(m, "q")
	enter(m)
	press(m, "t")
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("“Hej” — é"), Paste: true})
	enter(m)
	if v := m.View(); !strings.Contains(v, "cannot type") || !strings.Contains(v, "U+201C") {
		t.Fatalf("want untypeable error:\n%s", v)
	}
	esc(m) // back to the editor
	press(m, "U", "t")
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("“Hej” — é"), Paste: true})
	enter(m)
	enter(m)
	if len(m.cfg.Macros) != 1 || m.cfg.Macros[0].Steps[0].Text != "“Hej” — é" || m.cfg.Unicode != "ctrl_shift_u" {
		t.Fatalf("macros = %+v unicode %q", m.cfg.Macros, m.cfg.Unicode)
	}
	if err := m.cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	c2, err := config.Parse(m.cfg.Marshal())
	if err != nil || c2.Unicode != "ctrl_shift_u" {
		t.Fatalf("round trip: %v", err)
	}
}

func TestUnicodeFromTextError(t *testing.T) {
	m := newModel(t)
	m.cfg.HostLayout = "se"
	m.sel = 50
	choose(m, "macro")
	enter(m)
	typeText(m, "Fliptable2")
	enter(m)
	press(m, "t")
	flip := "(╯°□°)╯︵ ┻━┻"
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(flip), Paste: true})
	enter(m)
	if !strings.Contains(m.View(), "tab Turn on Unicode input") {
		t.Fatalf("want the Unicode button:\n%s", m.View())
	}
	x, y := find(t, m, "tab Turn on Unicode input")
	click(m, x, y)
	enter(m) // done in the step editor
	if m.cfg.Unicode != "ctrl_shift_u" || len(m.cfg.Macros) != 1 || m.cfg.Macros[0].Steps[0].Text != flip {
		t.Fatalf("unicode %q macros %+v", m.cfg.Unicode, m.cfg.Macros)
	}
	n, err := m.cfg.MacroBytes(m.cfg.Macros[0].Steps)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("table flip uses %d bytes", n)
}
