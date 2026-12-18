package config

import (
	"errors"
	"fmt"
	"regexp"

	"github.com/ScuttleSE/keychron/internal/keycode"
	"github.com/ScuttleSE/keychron/internal/macro"
)

// MaxLayers is the most layers the tool allows (QMK's 16-bit layer state;
// tap/hold layer keys reach layers 0-15).
const MaxLayers = 16

// SwitchLayers are the layers the Mac/Win switch on the back selects.
var SwitchLayers = []int{0, 2}

var layerName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

// CheckLayerName reports whether name can be used for a new or renamed
// layer at index self (-1 for a new layer).
func (c *Config) CheckLayerName(name string, self int) error {
	if !layerName.MatchString(name) {
		return errors.New("use letters, digits and _, starting with a letter")
	}
	for i, l := range c.Layers {
		if i != self && l.Name == name {
			return fmt.Errorf("a layer named %q already exists", name)
		}
	}
	return nil
}

// Clone returns a deep copy of the config.
func (c *Config) Clone() *Config {
	n := *c
	n.Layers = make([]Layer, len(c.Layers))
	for i, l := range c.Layers {
		nl := l
		nl.Keys = make([][]string, len(l.Keys))
		for r := range l.Keys {
			nl.Keys[r] = append([]string(nil), l.Keys[r]...)
		}
		nl.Encoder = append([]Encoder(nil), l.Encoder...)
		if l.RGB != nil {
			rgb := *l.RGB
			nl.RGB = &rgb
		}
		n.Layers[i] = nl
	}
	n.Macros = make([]Macro, len(c.Macros))
	for i, m := range c.Macros {
		n.Macros[i] = Macro{Name: m.Name, Steps: append([]macro.Step(nil), m.Steps...)}
	}
	n.TapDances = append([]TapDance(nil), c.TapDances...)
	if c.RGB != nil {
		rgb := *c.RGB
		n.RGB = &rgb
	}
	return &n
}

// LayerRef is a keycode that refers to a layer.
type LayerRef struct {
	Where string // e.g. "linux_base row 6 key 7", "knob on extra_fn", "tap dance esc_fn hold"
	Expr  string
}

// visit calls fn for every keycode in the config that can refer to a layer
// (keys, knobs and tap dance actions), with a description of its place.
func (c *Config) visit(fn func(where string, kc *string)) {
	for _, ly := range c.Layers {
		for r := range ly.Keys {
			for k := range ly.Keys[r] {
				fn(fmt.Sprintf("%s row %d key %d", ly.Name, r+1, k+1), &ly.Keys[r][k])
			}
		}
		for e := range ly.Encoder {
			fn("knob ↺ on "+ly.Name, &ly.Encoder[e].CCW)
			fn("knob ↻ on "+ly.Name, &ly.Encoder[e].CW)
		}
	}
	for i := range c.TapDances {
		t := &c.TapDances[i]
		for _, f := range tapDanceFields {
			if kc := f.get(t); *kc != "" {
				fn("tap dance "+t.Name+" "+f.name, kc)
			}
		}
	}
}

func refersToLayer(a keycode.Action) bool {
	switch a.Kind {
	case keycode.KindLayer, keycode.KindLayerTap, keycode.KindLayerMod:
		return true
	}
	return false
}

// LayerRefs lists the keycodes that refer to layer i.
func (c *Config) LayerRefs(i int) []LayerRef {
	ctx := c.Context()
	var out []LayerRef
	c.visit(func(where string, kc *string) {
		if a, err := keycode.AnalyzeExpr(*kc, ctx); err == nil && refersToLayer(a) && a.Layer == i {
			out = append(out, LayerRef{Where: where, Expr: *kc})
		}
	})
	return out
}

// relayer replaces the layers with newLayers. oldToNew maps each old layer
// index to its new index, or -1 if it was removed. Keycodes that refer to
// layers are rewritten; references to removed layers become KC_NO.
func (c *Config) relayer(newLayers []Layer, oldToNew []int) {
	oldCtx := c.Context()
	type fix struct {
		kc   *string
		a    keycode.Action
		gone bool
	}
	var fixes []fix
	// Find references while the keycodes still use the old layer names.
	c.visit(func(_ string, kc *string) {
		a, err := keycode.AnalyzeExpr(*kc, oldCtx)
		if err != nil || !refersToLayer(a) || a.Layer >= len(oldToNew) {
			return
		}
		f := fix{kc: kc, a: a}
		if n := oldToNew[a.Layer]; n < 0 {
			f.gone = true
		} else {
			f.a.Layer = n
		}
		fixes = append(fixes, f)
	})
	// Collect pointers again after the layers move: keys live in the layer
	// slices, which are shared between the old and new layer lists.
	c.Layers = newLayers
	newCtx := c.Context()
	newCtx.Macros, newCtx.TapDances = 32, 256
	for _, f := range fixes {
		if f.gone {
			*f.kc = "KC_NO"
		} else {
			*f.kc = f.a.Expr(newCtx)
		}
	}
}

func (c *Config) identity() []int {
	m := make([]int, len(c.Layers))
	for i := range m {
		m[i] = i
	}
	return m
}

// CopyLayer returns a deep copy of layer i under a new name.
func (c *Config) CopyLayer(i int, name string) Layer {
	l := c.Clone().Layers[i]
	l.Name = name
	return l
}

// EmptyLayer returns a layer of transparent keys with transparent knobs.
func (c *Config) EmptyLayer(name string) (Layer, error) {
	lay, err := c.Layout()
	if err != nil {
		return Layer{}, err
	}
	l := Layer{Name: name}
	for _, row := range lay.Rows() {
		keys := make([]string, len(row))
		for i := range keys {
			keys[i] = "_______"
		}
		l.Keys = append(l.Keys, keys)
	}
	for e := 0; e < lay.Encoders; e++ {
		l.Encoder = append(l.Encoder, Encoder{CCW: "_______", CW: "_______"})
	}
	return l, nil
}

// InsertLayer inserts l at index at.
func (c *Config) InsertLayer(at int, l Layer) error {
	if len(c.Layers) >= MaxLayers {
		return fmt.Errorf("at most %d layers", MaxLayers)
	}
	if err := c.CheckLayerName(l.Name, -1); err != nil {
		return err
	}
	if at < 0 || at > len(c.Layers) {
		return fmt.Errorf("position %d out of range", at)
	}
	// Write the new layer's own layer references by name, so they keep
	// pointing at the same layers after renumbering.
	ctx := c.Context()
	ctx.Macros, ctx.TapDances = 32, 256
	for r := range l.Keys {
		for k, kc := range l.Keys[r] {
			if a, err := keycode.AnalyzeExpr(kc, ctx); err == nil && refersToLayer(a) {
				l.Keys[r][k] = a.Expr(ctx)
			}
		}
	}
	m := c.identity()
	for i := range m {
		if i >= at {
			m[i] = i + 1
		}
	}
	layers := append(append(append([]Layer(nil), c.Layers[:at]...), l), c.Layers[at:]...)
	c.relayer(layers, m)
	return nil
}

// DeleteLayer removes layer i. Keys that referred to it become KC_NO.
func (c *Config) DeleteLayer(i int) error {
	if i < 0 || i >= len(c.Layers) {
		return fmt.Errorf("layer %d out of range", i)
	}
	if len(c.Layers) == 1 {
		return errors.New("cannot delete the only layer")
	}
	m := c.identity()
	for j := range m {
		switch {
		case j == i:
			m[j] = -1
		case j > i:
			m[j] = j - 1
		}
	}
	layers := append(append([]Layer(nil), c.Layers[:i]...), c.Layers[i+1:]...)
	c.relayer(layers, m)
	return nil
}

// MoveLayer moves layer i to index j.
func (c *Config) MoveLayer(i, j int) error {
	n := len(c.Layers)
	if i < 0 || i >= n || j < 0 || j >= n {
		return fmt.Errorf("layer position out of range")
	}
	order := c.identity() // order[new] = old
	order = append(order[:i], order[i+1:]...)
	order = append(order[:j], append([]int{i}, order[j:]...)...)
	m := make([]int, n)
	layers := make([]Layer, n)
	for newIdx, old := range order {
		m[old] = newIdx
		layers[newIdx] = c.Layers[old]
	}
	c.relayer(layers, m)
	return nil
}

// RenameLayer renames layer i and updates references to it.
func (c *Config) RenameLayer(i int, name string) error {
	if i < 0 || i >= len(c.Layers) {
		return fmt.Errorf("layer %d out of range", i)
	}
	if err := c.CheckLayerName(name, i); err != nil {
		return err
	}
	layers := append([]Layer(nil), c.Layers...)
	layers[i].Name = name
	c.relayer(layers, c.identity())
	return nil
}

// MacroCapacity returns the macro bytes available with the current number
// of layers. Layers and macros share the keyboard's storage: each layer
// beyond the 4 the capacity was measured with takes one keymap layer and
// its knob entries.
func (c *Config) MacroCapacity() int {
	lay, err := c.Layout()
	if err != nil {
		return 0
	}
	perLayer := lay.Matrix[0]*lay.Matrix[1]*2 + lay.Encoders*4
	return lay.MacroBuffer - (len(c.Layers)-4)*perLayer
}
