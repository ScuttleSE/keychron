// Package board converts between a live keyboard's VIA keymap and a config.
package board

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/ScuttleSE/keychron/internal/config"
	"github.com/ScuttleSE/keychron/internal/keycode"
	"github.com/ScuttleSE/keychron/internal/layout"
	"github.com/ScuttleSE/keychron/internal/macro"
	"github.com/ScuttleSE/keychron/internal/via"
)

// Read reads the keymap, encoders and macros from d into a config for the
// keyboard described by lay. Firmware before VIA protocol 12 cannot read
// encoders; their keycodes are then taken from ref. Layer and macro names and the host layout are
// taken from ref (which may be nil); layers are named layer0, layer1, ...
// when the layer count differs, and unnamed macros macro0, macro1, ...
func Read(d *via.Device, lay *layout.Layout, ref *config.Config) (*config.Config, error) {
	n, err := d.LayerCount()
	if err != nil {
		return nil, err
	}
	knob, _, err := d.HasEncoders()
	if err != nil {
		return nil, err
	}
	var names []string
	opts := macro.Options{Layout: "us"}
	if ref != nil {
		for _, l := range ref.Layers {
			names = append(names, l.Name)
		}
		opts = ref.MacroOptions()
	}
	if len(names) != n {
		names = make([]string, n)
		for i := range names {
			names[i] = fmt.Sprintf("layer%d", i)
		}
	}
	km, err := d.Keymap(n, lay.Matrix[0], lay.Matrix[1])
	if err != nil {
		return nil, err
	}
	c := &config.Config{Keyboard: lay.Name}
	if ref != nil {
		// Tap dances live in the firmware and cannot be read back.
		c.Syntax, c.HostLayout, c.Unicode = ref.Syntax, ref.HostLayout, ref.Unicode
		c.TapDances = append([]config.TapDance(nil), ref.TapDances...)
		c.RGB = ref.RGB
	}
	raw, err := d.Macros()
	if err != nil {
		return nil, err
	}
	last := -1
	for i, m := range raw {
		if len(m) > 0 {
			last = i
		}
	}
	for i := 0; i <= last; i++ {
		name := fmt.Sprintf("macro%d", i)
		if ref != nil && i < len(ref.Macros) {
			name = ref.Macros[i].Name
		}
		c.Macros = append(c.Macros, config.Macro{Name: name})
	}
	ctx := c.Context()
	ctx.Layers = names
	ctx.Macros, ctx.TapDances = 32, 256
	for i := range c.Macros {
		steps, err := macro.Decode(raw[i], opts, ctx)
		if err != nil {
			return nil, fmt.Errorf("macro %d: %w", i, err)
		}
		c.Macros[i].Steps = steps
	}
	rows := lay.Rows()
	for l := 0; l < n; l++ {
		ly := config.Layer{Name: names[l]}
		for _, row := range rows {
			var keys []string
			for _, i := range row {
				m := lay.Keys[i].Matrix
				keys = append(keys, keycode.Decode(km[l][m[0]][m[1]], ctx))
			}
			ly.Keys = append(ly.Keys, keys)
		}
		for e := 0; e < lay.Encoders && knob; e++ {
			ccw, err := d.Encoder(l, e, false)
			if err != nil {
				return nil, err
			}
			cw, err := d.Encoder(l, e, true)
			if err != nil {
				return nil, err
			}
			ly.Encoder = append(ly.Encoder, config.Encoder{CCW: keycode.Decode(ccw, ctx), CW: keycode.Decode(cw, ctx)})
		}
		if ref != nil && len(ref.Layers) == n {
			ly.RGB = ref.Layers[l].RGB // lighting lives in the firmware
			if !knob {
				ly.Encoder = append([]config.Encoder(nil), ref.Layers[l].Encoder...)
			}
		}
		c.Layers = append(c.Layers, ly)
	}
	return c, nil
}

// Write is one keycode write to the keyboard.
type Write struct {
	Layer   int
	Matrix  [2]int // for keys
	Encoder int    // for encoders, -1 for keys
	CW      bool
	Code    uint16
}

// Plan returns the writes needed to make the keyboard (current, as read by
// Read) match want. Both must have the same number of layers.
func Plan(lay *layout.Layout, current, want *config.Config) ([]Write, error) {
	if len(current.Layers) != len(want.Layers) {
		return nil, fmt.Errorf("the keyboard has %d layers, the file has %d; layer count changes need a flash", len(current.Layers), len(want.Layers))
	}
	cctx, wctx := current.Context(), want.Context()
	cctx.Macros, cctx.TapDances = 32, 256
	wctx.Macros, wctx.TapDances = 32, 256
	enc := func(kc string, ctx keycode.Context) (uint16, error) { return keycode.Encode(kc, ctx) }
	var out []Write
	for l := range want.Layers {
		cur, w := current.Layers[l].Flat(), want.Layers[l].Flat()
		for i, k := range lay.Keys {
			a, _ := enc(cur[i], cctx)
			b, err := enc(w[i], wctx)
			if err != nil {
				return nil, fmt.Errorf("layer %s key %d: %w", want.Layers[l].Name, i+1, err)
			}
			if a != b {
				out = append(out, Write{Layer: l, Matrix: k.Matrix, Encoder: -1, Code: b})
			}
		}
		for e := 0; e < min(lay.Encoders, len(want.Layers[l].Encoder)); e++ {
			we := want.Layers[l].Encoder[e]
			var ce config.Encoder
			if e < len(current.Layers[l].Encoder) {
				ce = current.Layers[l].Encoder[e]
			}
			for _, dir := range []struct {
				cw   bool
				c, w string
			}{{false, ce.CCW, we.CCW}, {true, ce.CW, we.CW}} {
				a, _ := enc(dir.c, cctx)
				b, err := enc(dir.w, wctx)
				if err != nil {
					return nil, fmt.Errorf("layer %s knob: %w", want.Layers[l].Name, err)
				}
				if a != b || dir.c == "" {
					out = append(out, Write{Layer: l, Encoder: e, CW: dir.cw, Code: b})
				}
			}
		}
	}
	return out, nil
}

// Apply performs the writes. They are stored in the keyboard's EEPROM and
// survive unplugging, but a new firmware flash resets them.
func Apply(d *via.Device, writes []Write) error {
	for _, w := range writes {
		var err error
		if w.Encoder < 0 {
			err = d.SetKeycode(w.Layer, w.Matrix[0], w.Matrix[1], w.Code)
		} else {
			err = d.SetEncoder(w.Layer, w.Encoder, w.CW, w.Code)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// Result reports what Push changed.
type Result struct {
	Keys     int    // keycodes written
	Macros   bool   // macro buffer rewritten
	NoKnob   bool   // the firmware cannot write the knob; it was skipped
	Protocol uint16 // VIA protocol version
}

func (r Result) String() string {
	var s string
	switch {
	case r.Keys == 0 && !r.Macros:
		s = "the keyboard already matches"
	case r.Macros:
		s = fmt.Sprintf("wrote %d keycode(s) and the macros (verified)", r.Keys)
	default:
		s = fmt.Sprintf("wrote %d keycode(s) (verified)", r.Keys)
	}
	if r.NoKnob {
		s += "; " + KnobWarning(r.Protocol)
	}
	return s
}

// KnobWarning explains why the knob was not read or written.
func KnobWarning(protocol uint16) string {
	return fmt.Sprintf("knob skipped: the firmware speaks VIA protocol %d, knob changes need 12 or newer (update the firmware or flash)", protocol)
}

// Push makes the keyboard match want, including macros, and verifies the
// result.
func Push(d *via.Device, lay *layout.Layout, want *config.Config) (Result, error) {
	var res Result
	knob, v, err := d.HasEncoders()
	if err != nil {
		return res, err
	}
	res.NoKnob, res.Protocol = !knob && lay.Encoders > 0, v
	cur, err := Read(d, lay, want)
	if err != nil {
		return res, err
	}
	writes, err := Plan(lay, cur, want)
	if err != nil {
		return res, err
	}
	wantMacros, err := want.MacroBuffer()
	if err != nil {
		return res, err
	}
	same := func() (bool, error) {
		raw, err := d.MacroBuffer()
		if err != nil {
			return false, err
		}
		return bytes.Equal(bytes.TrimRight(raw, "\x00"), bytes.TrimRight(wantMacros, "\x00")), nil
	}
	ok, err := same()
	if err != nil {
		return res, err
	}
	if !ok {
		if err := d.SetMacroBuffer(wantMacros); err != nil {
			return res, fmt.Errorf("write macros: %w", err)
		}
		res.Macros = true
	}
	if err := Apply(d, writes); err != nil {
		return res, err
	}
	res.Keys = len(writes)
	after, err := Read(d, lay, want)
	if err != nil {
		return res, err
	}
	if left, _ := Plan(lay, after, want); len(left) > 0 {
		return res, fmt.Errorf("verification failed: %d keycode(s) differ after writing", len(left))
	}
	if ok, err := same(); err != nil || !ok {
		return res, errors.New("verification failed: macros differ after writing")
	}
	return res, nil
}
