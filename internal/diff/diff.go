// Package diff computes semantic differences between two configs.
package diff

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/ScuttleSE/keychron/internal/config"
	"github.com/ScuttleSE/keychron/internal/keycode"
	"github.com/ScuttleSE/keychron/internal/macro"
)

// Change is one difference between two configs.
type Change struct {
	Layer string // layer name in the new config (or old, if removed)
	Where string // human-readable position, e.g. "row 4 key 1 (Caps)"
	Old   string // empty if added
	New   string // empty if removed

	OldDesc, NewDesc string // plain-language descriptions, if known
}

func (c Change) String() string {
	switch {
	case c.Layer == "tap dance" && c.Old == "":
		return fmt.Sprintf("tap dance %s added: %s", c.Where, c.New)
	case c.Layer == "tap dance" && c.New == "":
		return fmt.Sprintf("tap dance %s removed", c.Where)
	case c.Layer == "tap dance":
		return fmt.Sprintf("tap dance %s: %s → %s", c.Where, c.Old, c.New)
	case c.Layer == "macros" && c.Old == "":
		return fmt.Sprintf("macro %s added: %s", c.Where, c.New)
	case c.Layer == "macros" && c.New == "":
		return fmt.Sprintf("macro %s removed", c.Where)
	case c.Layer == "macros":
		return fmt.Sprintf("macro %s: %s → %s", c.Where, c.Old, c.New)
	case c.Old == "":
		return fmt.Sprintf("%s: %s added", c.Layer, c.Where)
	case c.New == "":
		return fmt.Sprintf("%s: %s removed", c.Layer, c.Where)
	}
	o, n := c.Old, c.New
	if c.OldDesc != "" && c.NewDesc != "" {
		o, n = c.OldDesc, c.NewDesc
	}
	return fmt.Sprintf("%s %s: %s → %s", c.Layer, c.Where, o, n)
}

// QMK returns the change with QMK expressions instead of descriptions.
func (c Change) QMK() string {
	c.OldDesc, c.NewDesc = "", ""
	return c.String()
}

func describe(kc string, ctx keycode.Context) string {
	a, err := keycode.AnalyzeExpr(kc, ctx)
	if err != nil {
		return ""
	}
	return a.Describe(ctx)
}

// keyNames names physical keys after Keychron's default Windows base layer.
func keyNames(c *config.Config) []string {
	def := config.Default()
	if def.Keyboard != c.Keyboard {
		return nil
	}
	var out []string
	ctx := def.Context()
	for _, kc := range def.Layers[2].Flat() {
		code, _ := keycode.Encode(kc, ctx)
		out = append(out, keycode.KeyDescription(code))
	}
	return out
}

func same(a, b string, actx, bctx keycode.Context) bool {
	if a == b {
		return true
	}
	x, err1 := keycode.Encode(a, actx)
	y, err2 := keycode.Encode(b, bctx)
	return err1 == nil && err2 == nil && x == y
}

// Configs returns the changes from old to new. Keycodes are compared by
// value, so aliases (KC_LOPT and KC_LALT) are equal. Layers are compared by
// position; a renamed layer is reported once.
func Configs(old, new *config.Config) []Change {
	actx, bctx := old.Context(), new.Context()
	actx.Macros, bctx.Macros = 32, 32
	actx.TapDances, bctx.TapDances = 256, 256
	names := keyNames(new)
	var out []Change
	if old.Keyboard != new.Keyboard {
		return []Change{{Layer: "keyboard", Where: "target", Old: old.Keyboard, New: new.Keyboard}}
	}
	for l := 0; l < max(len(old.Layers), len(new.Layers)); l++ {
		if l >= len(old.Layers) {
			out = append(out, Change{Layer: new.Layers[l].Name, Where: fmt.Sprintf("layer %d", l), New: "added"})
			continue
		}
		if l >= len(new.Layers) {
			out = append(out, Change{Layer: old.Layers[l].Name, Where: fmt.Sprintf("layer %d", l), Old: "removed"})
			continue
		}
		a, b := old.Layers[l], new.Layers[l]
		if a.Name != b.Name {
			out = append(out, Change{Layer: b.Name, Where: "name", Old: a.Name, New: b.Name, OldDesc: a.Name, NewDesc: b.Name})
		}
		i := 0
		for r := 0; r < max(len(a.Keys), len(b.Keys)); r++ {
			var ar, br []string
			if r < len(a.Keys) {
				ar = a.Keys[r]
			}
			if r < len(b.Keys) {
				br = b.Keys[r]
			}
			for k := 0; k < max(len(ar), len(br)); k++ {
				where := fmt.Sprintf("row %d key %d", r+1, k+1)
				if i < len(names) && names[i] != "" {
					where += " (" + names[i] + ")"
				}
				i++
				var x, y string
				if k < len(ar) {
					x = ar[k]
				}
				if k < len(br) {
					y = br[k]
				}
				if !same(x, y, actx, bctx) {
					out = append(out, Change{Layer: b.Name, Where: where, Old: x, New: y})
				}
			}
		}
		for e := 0; e < max(len(a.Encoder), len(b.Encoder)); e++ {
			var x, y config.Encoder
			if e < len(a.Encoder) {
				x = a.Encoder[e]
			}
			if e < len(b.Encoder) {
				y = b.Encoder[e]
			}
			if !same(x.CCW, y.CCW, actx, bctx) {
				out = append(out, Change{Layer: b.Name, Where: fmt.Sprintf("knob %d ↺", e), Old: x.CCW, New: y.CCW})
			}
			if !same(x.CW, y.CW, actx, bctx) {
				out = append(out, Change{Layer: b.Name, Where: fmt.Sprintf("knob %d ↻", e), Old: x.CW, New: y.CW})
			}
		}
	}
	out = append(out, tapDanceChanges(old, new, actx, bctx)...)
	out = append(out, macroChanges(old, new)...)
	for i := range out {
		if out[i].Layer == "macros" || out[i].Layer == "tap dance" {
			continue
		}
		if out[i].Old != "" && out[i].New != "" {
			out[i].OldDesc, out[i].NewDesc = describe(out[i].Old, actx), describe(out[i].New, bctx)
		}
	}
	return out
}

// KeepNames copies keycode spellings from old into new wherever both mean
// the same keycode, so that rewriting a file does not churn aliases.
func KeepNames(old, new *config.Config) {
	actx, bctx := old.Context(), new.Context()
	actx.Macros, bctx.Macros = 32, 32
	actx.TapDances, bctx.TapDances = 256, 256
	for l := 0; l < min(len(old.Layers), len(new.Layers)); l++ {
		a, b := old.Layers[l], new.Layers[l]
		for r := 0; r < min(len(a.Keys), len(b.Keys)); r++ {
			for k := 0; k < min(len(a.Keys[r]), len(b.Keys[r])); k++ {
				if same(a.Keys[r][k], b.Keys[r][k], actx, bctx) {
					b.Keys[r][k] = a.Keys[r][k]
				}
			}
		}
		for e := 0; e < min(len(a.Encoder), len(b.Encoder)); e++ {
			if same(a.Encoder[e].CCW, b.Encoder[e].CCW, actx, bctx) {
				b.Encoder[e].CCW = a.Encoder[e].CCW
			}
			if same(a.Encoder[e].CW, b.Encoder[e].CW, actx, bctx) {
				b.Encoder[e].CW = a.Encoder[e].CW
			}
		}
	}
}

func macroChanges(old, new *config.Config) []Change {
	actx, bctx := old.Context(), new.Context()
	var out []Change
	for i := 0; i < max(len(old.Macros), len(new.Macros)); i++ {
		switch {
		case i >= len(old.Macros):
			m := new.Macros[i]
			out = append(out, Change{Layer: "macros", Where: m.Name, New: macro.Describe(m.Steps)})
		case i >= len(new.Macros):
			m := old.Macros[i]
			out = append(out, Change{Layer: "macros", Where: m.Name, Old: macro.Describe(m.Steps)})
		default:
			a, b := old.Macros[i], new.Macros[i]
			x, _ := macro.Encode(a.Steps, old.MacroOptions(), actx)
			y, _ := macro.Encode(b.Steps, new.MacroOptions(), bctx)
			if a.Name != b.Name {
				out = append(out, Change{Layer: "macros", Where: fmt.Sprintf("macro %d name", i), Old: a.Name, New: b.Name})
			}
			if !bytes.Equal(x, y) {
				out = append(out, Change{Layer: "macros", Where: b.Name, Old: macro.Describe(a.Steps), New: macro.Describe(b.Steps)})
			}
		}
	}
	return out
}

// DescribeTapDance summarises a tap dance's actions.
func DescribeTapDance(t config.TapDance, ctx keycode.Context) string {
	var parts []string
	for _, f := range []struct{ n, kc string }{{"tap", t.Tap}, {"hold", t.Hold}, {"double tap", t.DoubleTap}, {"tap+hold", t.TapHold}} {
		if f.kc != "" {
			d := describe(f.kc, ctx)
			if d == "" {
				d = f.kc
			}
			parts = append(parts, f.n+": "+d)
		}
	}
	return strings.Join(parts, " · ")
}

func tapDanceChanges(old, new *config.Config, actx, bctx keycode.Context) []Change {
	var out []Change
	for i := 0; i < max(len(old.TapDances), len(new.TapDances)); i++ {
		switch {
		case i >= len(old.TapDances):
			t := new.TapDances[i]
			out = append(out, Change{Layer: "tap dance", Where: t.Name, New: DescribeTapDance(t, bctx)})
		case i >= len(new.TapDances):
			out = append(out, Change{Layer: "tap dance", Where: old.TapDances[i].Name, Old: "x"})
		default:
			a, b := old.TapDances[i], new.TapDances[i]
			if a.Name != b.Name || !same(a.Tap, b.Tap, actx, bctx) || !same(a.Hold, b.Hold, actx, bctx) ||
				!same(a.DoubleTap, b.DoubleTap, actx, bctx) || !same(a.TapHold, b.TapHold, actx, bctx) {
				out = append(out, Change{Layer: "tap dance", Where: b.Name, Old: DescribeTapDance(a, actx), New: DescribeTapDance(b, bctx)})
			}
		}
	}
	return out
}
