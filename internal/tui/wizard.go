package tui

import (
	"fmt"
	"strconv"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ScuttleSE/keychron/internal/color"
	"github.com/ScuttleSE/keychron/internal/config"
	"github.com/ScuttleSE/keychron/internal/diff"
	"github.com/ScuttleSE/keychron/internal/keycode"
)

// step is one screen of the guided editor.
type step interface {
	view(z *zones) string
	handle(tea.KeyMsg) (done, back bool)
}

type listStep struct {
	*list
	onDone func(string)
}

func (s *listStep) handle(msg tea.KeyMsg) (bool, bool) {
	v, done, back := s.update(msg)
	if done {
		s.onDone(v)
	}
	return done, back
}

type modsStep struct {
	*modsPicker
	onDone func(uint16)
}

func (s *modsStep) handle(msg tea.KeyMsg) (bool, bool) {
	v, done, back := s.update(msg)
	if done {
		s.onDone(v)
	}
	return done, back
}

// wizard runs a sequence of steps that build one keycode. esc goes back one
// step; esc on the first step cancels.
type wizard struct {
	steps    []step
	result   string
	finished bool
}

func (w *wizard) push(s step) { w.steps = append(w.steps, s) }

func (w *wizard) finish(expr string) {
	w.result, w.finished = expr, true
}

// update returns true when the wizard is over (finished or cancelled).
func (w *wizard) update(msg tea.KeyMsg) bool {
	cur := w.steps[len(w.steps)-1]
	n := len(w.steps)
	done, back := cur.handle(msg)
	switch {
	case w.finished:
		return true
	case back:
		w.steps = w.steps[:len(w.steps)-1]
		return len(w.steps) == 0
	case done && len(w.steps) == n:
		// A step finished without pushing another or finishing: stay.
	}
	return false
}

func (w *wizard) view(z *zones) string { return w.steps[len(w.steps)-1].view(z) }

func (w *wizard) top() step { return w.steps[len(w.steps)-1] }

var kindItems = []item{
	{title: "Normal key", detail: "a letter, Esc, F5, volume, RGB …", value: "key"},
	{title: "Shortcut", detail: "modifiers + key, e.g. Ctrl+Shift+T", value: "shortcut"},
	{title: "Tap for a key, hold for a modifier", detail: "e.g. tap Esc, hold Ctrl", value: "modtap"},
	{title: "Tap for a key, hold for a layer", detail: "e.g. tap Space, hold the Fn layer", value: "layertap"},
	{title: "Layer key", detail: "hold, toggle or switch to a layer", value: "layer"},
	{title: "One-shot modifier", detail: "Shift/Ctrl/… for the next key only", value: "oneshot"},
	{title: "Tap dance", detail: "different actions for tap, hold, double tap (tap_dances: in keyboard.yaml)", value: "tapdance"},
	{title: "Run a macro", detail: "type text or a key sequence; make new macros here", value: "macro"},
	{title: "Same as the layer below", detail: "transparent", value: "transparent"},
	{title: "Disabled", detail: "does nothing", value: "none"},
	{title: "QMK expression", detail: "advanced: type any QMK keycode", value: "advanced"},
}

// noKeyItem lets a shortcut hold only its modifiers, e.g. KC_HYPR.
var noKeyItem = item{title: "No key", detail: "modifiers only, e.g. a Hyper key", value: "KC_NO"}

var kindOf = map[keycode.Kind]string{
	keycode.KindNone: "none", keycode.KindTransparent: "transparent", keycode.KindKey: "key",
	keycode.KindShortcut: "shortcut", keycode.KindModTap: "modtap", keycode.KindLayerTap: "layertap",
	keycode.KindLayer: "layer", keycode.KindOneShotMod: "oneshot", keycode.KindMacro: "macro", keycode.KindTapDance: "tapdance",
}

var modeItems = []item{
	{title: "Hold", detail: "the layer is on while the key is held", value: "hold"},
	{title: "Toggle", detail: "press to turn on, press again to turn off", value: "toggle"},
	{title: "Switch to", detail: "press to switch to it (turns other layers off)", value: "to"},
	{title: "Hold, or tap 5× to lock", detail: "like Hold; five taps keep it on", value: "tap-toggle"},
	{title: "One-shot", detail: "on for the next key press only", value: "oneshot"},
	{title: "Set default", detail: "make it the base layer until restart", value: "default"},
}

// newWizard builds the guided editor for the given target, starting from
// the current keycode.
func (m *Model) newWizard(t target) *wizard {
	ctx := m.ctx()
	cur := m.current(t)
	a, err := keycode.AnalyzeExpr(cur, ctx)
	if err != nil {
		a = keycode.Action{Kind: keycode.KindOther}
	}
	where := fmt.Sprintf("%s · %s", m.cfg.Layers[m.layer].Name, m.targetName(t))
	w := &wizard{}
	keyName := func(code uint16) string { return keycode.Decode(code, ctx) }

	keyList := func(title string, items []item, current uint16, done func(uint16)) step {
		l := newList(where+" · "+title, items, keyName(current))
		l.capture = captureKey
		return &listStep{list: l, onDone: func(v string) {
			code, _ := keycode.Encode(v, ctx)
			done(code)
		}}
	}
	layerList := func(title string, limit int, done func(int)) step {
		var items []item
		for i, ly := range m.cfg.Layers {
			if i < limit {
				items = append(items, item{title: ly.Name, detail: fmt.Sprintf("layer %d", i), value: strconv.Itoa(i)})
			}
		}
		l := newList(where+" · "+title, items, strconv.Itoa(a.Layer))
		return &listStep{list: l, onDone: func(v string) {
			n, _ := strconv.Atoi(v)
			done(n)
		}}
	}
	modsStepFor := func(title string, done func(uint16)) step {
		return &modsStep{modsPicker: newModsPicker(where+" · "+title, a.Mods), onDone: done}
	}
	finish := func(act keycode.Action) { w.finish(act.Expr(ctx)) }

	items := kindItems
	if t != targetKey {
		// Holding makes no sense for knob turns.
		items = nil
		for _, it := range kindItems {
			if it.value != "modtap" && it.value != "layertap" {
				items = append(items, it)
			}
		}
	}
	kinds := newList(where+" · what should it do?", items, kindOf[a.Kind])
	kinds.hint = "now: " + a.Describe(ctx)
	w.push(&listStep{list: kinds, onDone: func(kind string) {
		switch kind {
		case "key":
			w.push(keyList("key", keyItems(false), a.Key, func(k uint16) { finish(keycode.Action{Kind: keycode.KindKey, Key: k}) }))
		case "shortcut":
			w.push(modsStepFor("shortcut: modifiers", func(mods uint16) {
				w.push(keyList("shortcut: key", append([]item{noKeyItem}, keyItems(true)...), a.Key, func(k uint16) {
					finish(keycode.Action{Kind: keycode.KindShortcut, Mods: mods, Key: k})
				}))
			}))
		case "modtap":
			w.push(keyList("tap: key", keyItems(true), a.Key, func(k uint16) {
				w.push(modsStepFor("hold: modifiers", func(mods uint16) {
					finish(keycode.Action{Kind: keycode.KindModTap, Mods: mods, Key: k})
				}))
			}))
		case "layertap":
			w.push(keyList("tap: key", keyItems(true), a.Key, func(k uint16) {
				w.push(layerList("hold: layer", 16, func(l int) {
					finish(keycode.Action{Kind: keycode.KindLayerTap, Key: k, Layer: l})
				}))
			}))
		case "layer":
			w.push(layerList("layer", 32, func(l int) {
				mode := a.Mode
				if mode == "" {
					mode = "hold"
				}
				modes := newList(where+" · layer "+m.cfg.Layers[l].Name+": how?", modeItems, mode)
				w.push(&listStep{list: modes, onDone: func(mode string) {
					finish(keycode.Action{Kind: keycode.KindLayer, Layer: l, Mode: mode})
				}})
			}))
		case "oneshot":
			w.push(modsStepFor("one-shot modifiers", func(mods uint16) {
				finish(keycode.Action{Kind: keycode.KindOneShotMod, Mods: mods})
			}))
		case "macro":
			n := -1
			if a.Kind == keycode.KindMacro {
				n = a.N
			}
			w.push(m.macroStep(w, where, n, finish))
		case "tapdance":
			if len(m.cfg.TapDances) == 0 {
				kinds.err = "no tap dances yet: add a tap_dances: section to keyboard.yaml (see the README)"
				return
			}
			var items []item
			for i, td := range m.cfg.TapDances {
				items = append(items, item{title: td.Name, detail: diff.DescribeTapDance(td, ctx), value: strconv.Itoa(i)})
			}
			l := newList(where+" · tap dance", items, strconv.Itoa(a.N))
			w.push(&listStep{list: l, onDone: func(v string) {
				n, _ := strconv.Atoi(v)
				finish(keycode.Action{Kind: keycode.KindTapDance, N: n})
			}})
		case "transparent":
			w.finish("_______")
		case "none":
			w.finish("KC_NO")
		case "advanced":
			layer := "1"
			if len(m.cfg.Layers) > 1 {
				layer = m.cfg.Layers[1].Name
			}
			var adv []item
			for _, e := range keycode.Templates(layer) {
				adv = append(adv, item{title: e, detail: "template", value: e})
			}
			for _, n := range keycode.Names() {
				adv = append(adv, item{title: n, detail: keycode.Label(n, 10), value: n})
			}
			l := newList(where+" · QMK expression", adv, cur)
			l.freeText = true
			l.query = ""
			l.hint = "type an expression like LT(" + layer + ", KC_SPC); tab copies the selection"
			l.validate = func(v string) error { return keycode.Validate(v, ctx) }
			w.push(&listStep{list: l, onDone: func(v string) { w.finish(v) }})
		}
	}})
	return w
}

func (m *Model) targetName(t target) string {
	switch t {
	case targetCCW:
		return "knob ↺"
	case targetCW:
		return "knob ↻"
	}
	def := m.defaultLabels()
	if m.sel < len(def) && def[m.sel] != "" {
		return def[m.sel] + " key"
	}
	return fmt.Sprintf("key %d", m.sel+1)
}

// newRGBWizard edits the lighting of the current layer.
func (m *Model) newRGBWizard() *wizard {
	ly := &m.cfg.Layers[m.layer]
	where := ly.Name + " · lighting"
	cur := config.LayerRGB{Keys: "mapped", Others: "keep"}
	if ly.RGB != nil {
		cur = *ly.RGB
	}
	w := &wizard{}
	items := []item{
		{title: "No layer lighting", detail: "use the normal RGB effect", value: ""},
		{title: "All lights off", detail: "every key dark while this layer is active", value: "off"},
	}
	for _, n := range color.Names() {
		if n != "black" && n != "off" {
			items = append(items, item{title: n, detail: "", value: n})
		}
	}
	colors := newList(where+" · colour while this layer is active", items, cur.Color)
	colors.hint = "or type #rrggbb and press enter"
	colors.freeText = true
	colors.validate = func(v string) error {
		_, err := color.Parse(v)
		return err
	}
	w.push(&listStep{list: colors, onDone: func(c string) {
		if c == "" {
			w.finish("")
			return
		}
		if c == "off" || c == "black" || c == "#000000" {
			w.finish("off|all|")
			return
		}
		keys := newList(where+" · which keys light up?", []item{
			{title: "Keys that do something on this layer", detail: "mapped", value: "mapped"},
			{title: "All keys", detail: "all", value: "all"},
		}, cur.Keys)
		w.push(&listStep{list: keys, onDone: func(k string) {
			others := newList(where+" · other keys?", []item{
				{title: "Keep the normal effect", detail: "keep", value: "keep"},
				{title: "Turn them off", detail: "off", value: "off"},
			}, cur.Others)
			w.push(&listStep{list: others, onDone: func(o string) {
				r := config.LayerRGB{Color: c}
				if k != "mapped" {
					r.Keys = k
				}
				if o != "keep" {
					r.Others = o
				}
				w.finish(fmt.Sprintf("%s|%s|%s", r.Color, r.Keys, r.Others))
			}})
		}})
	}})
	return w
}
