package keycode

import (
	"fmt"
	"sort"
	"strings"
)

// Readable syntax for keyboard.yaml. A key is written as either a string
// or a small map:
//
//	esc, a, f1, vol+          plain keys by friendly name
//	ctrl+shift+t              shortcut: modifiers + key
//	{tap: esc, hold: ctrl}    tap for a key, hold for modifiers
//	{tap: space, layer: fn}   tap for a key, hold for a layer
//	{layer: fn}               hold for a layer (mode: hold)
//	{layer: fn, mode: toggle} other layer modes: toggle, to, tap-toggle, oneshot, default
//	{layer: fn, mods: alt}    hold for a layer with modifiers
//	{oneshot: shift}          modifiers for the next key only
//	{macro: email}            run a macro (by name or number)
//	{tapdance: semi}          a tap dance (by name or number)
//
// Any QMK expression (KC_ESC, LCTL_T(KC_ESC), MO(fn)) is accepted as well.

// FromString converts a readable or QMK string to a QMK expression.
func FromString(s string, ctx Context) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", fmt.Errorf("empty keycode")
	}
	if strings.Contains(s, "(") {
		return s, nil
	}
	if _, ok := byName[s]; ok {
		return s, nil
	}
	if c, ok := LookupKey(s); ok {
		return Decode(c, ctx), nil
	}
	// Modifiers only: hyper, ctrl+shift.
	if m, err := ParseMods(s); err == nil {
		return Decode(m<<8, ctx), nil
	}
	// Shortcut: split at the last "+" that has text after it ("vol+" was
	// handled above, "ctrl+vol+" splits into ctrl and vol+).
	if i := strings.Index(s, "+"); i > 0 && i < len(s)-1 {
		for j := len(s) - 2; j > 0; j-- {
			if s[j] != '+' {
				continue
			}
			mods, key := s[:j], s[j+1:]
			m, err := ParseMods(mods)
			if err != nil {
				continue
			}
			k, ok := LookupKey(key)
			if !ok {
				return "", fmt.Errorf("unknown key %q in %q", key, s)
			}
			if k > 0xFF {
				return "", fmt.Errorf("%q cannot be combined with modifiers", key)
			}
			return Decode(m<<8|k, ctx), nil
		}
	}
	return "", fmt.Errorf("unknown key %q", s)
}

// FromMap converts a readable map form to a QMK expression.
func FromMap(m map[string]string, ctx Context) (string, error) {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	has := func(names ...string) bool {
		if len(names) != len(m) {
			return false
		}
		for _, n := range names {
			if _, ok := m[n]; !ok {
				return false
			}
		}
		return true
	}
	layerNum := func(name string) (int, error) {
		l, err := ctx.layer(name, 32)
		return int(l), err
	}
	tapKey := func() (uint16, error) {
		k, ok := LookupKey(m["tap"])
		if !ok {
			return 0, fmt.Errorf("unknown key %q", m["tap"])
		}
		if k > 0xFF {
			return 0, fmt.Errorf("%q cannot be used as a tap key", m["tap"])
		}
		return k, nil
	}
	var a Action
	switch {
	case has("tap", "hold"):
		k, err := tapKey()
		if err != nil {
			return "", err
		}
		mods, err := ParseMods(m["hold"])
		if err != nil {
			return "", fmt.Errorf("hold: %w (use layer: for layers)", err)
		}
		a = Action{Kind: KindModTap, Key: k, Mods: mods}
	case has("tap", "layer"):
		k, err := tapKey()
		if err != nil {
			return "", err
		}
		l, err := ctx.layer(m["layer"], 16)
		if err != nil {
			return "", err
		}
		a = Action{Kind: KindLayerTap, Key: k, Layer: int(l)}
	case has("layer"), has("layer", "mode"):
		mode := m["mode"]
		if mode == "" {
			mode = "hold"
		}
		if _, ok := layerModeBase[mode]; !ok {
			return "", fmt.Errorf("unknown layer mode %q (use %s)", mode, strings.Join(LayerModes, ", "))
		}
		l, err := layerNum(m["layer"])
		if err != nil {
			return "", err
		}
		a = Action{Kind: KindLayer, Layer: l, Mode: mode}
	case has("layer", "mods"):
		l, err := ctx.layer(m["layer"], 16)
		if err != nil {
			return "", err
		}
		mods, err := ParseMods(m["mods"])
		if err != nil {
			return "", err
		}
		a = Action{Kind: KindLayerMod, Layer: int(l), Mods: mods}
	case has("macro"):
		n, err := indexOf(m["macro"], ctx.MacroNames, ctx.Macros, "macro")
		if err != nil {
			return "", err
		}
		a = Action{Kind: KindMacro, N: n}
	case has("tapdance"):
		n, err := indexOf(m["tapdance"], ctx.TapDanceNames, ctx.TapDances, "tap dance")
		if err != nil {
			return "", err
		}
		a = Action{Kind: KindTapDance, N: n}
	case has("oneshot"):
		mods, err := ParseMods(m["oneshot"])
		if err != nil {
			return "", err
		}
		a = Action{Kind: KindOneShotMod, Mods: mods}
	default:
		return "", fmt.Errorf("unknown key form {%s}; see the README for the forms", strings.Join(keys, ", "))
	}
	return a.Expr(ctx), nil
}

// Readable returns the readable form of a QMK expression: a plain string
// (esc, ctrl+shift+t) or a map. Expressions without a readable form are
// returned unchanged as a string.
func Readable(expr string, ctx Context) (string, map[string]string) {
	a, err := AnalyzeExpr(expr, ctx)
	if err != nil {
		return expr, nil
	}
	layer := ctx.layerName(uint16(a.Layer))
	switch a.Kind {
	case KindNone, KindTransparent:
		return FriendlyName(a.Code()), nil
	case KindKey:
		if f := FriendlyName(a.Key); f != "" {
			return f, nil
		}
	case KindShortcut:
		if a.Key == 0 {
			return readableMods(a.Mods), nil
		}
		if f := FriendlyName(a.Key); f != "" {
			return readableMods(a.Mods) + "+" + f, nil
		}
	case KindModTap:
		if f := FriendlyName(a.Key); f != "" {
			return "", map[string]string{"tap": f, "hold": strings.Join(ModNames(a.Mods), "+")}
		}
	case KindLayerTap:
		if f := FriendlyName(a.Key); f != "" {
			return "", map[string]string{"tap": f, "layer": layer}
		}
	case KindLayer:
		if a.Mode == "hold" {
			return "", map[string]string{"layer": layer}
		}
		if a.Mode != "persistent-default" {
			return "", map[string]string{"layer": layer, "mode": a.Mode}
		}
	case KindLayerMod:
		return "", map[string]string{"layer": layer, "mods": strings.Join(ModNames(a.Mods), "+")}
	case KindOneShotMod:
		return "", map[string]string{"oneshot": strings.Join(ModNames(a.Mods), "+")}
	case KindMacro:
		return "", map[string]string{"macro": ctx.macroName(a.N)}
	case KindTapDance:
		return "", map[string]string{"tapdance": ctx.tapDanceName(a.N)}
	}
	return a.Expr(ctx), nil
}

// MapOrder is the order in which map fields are written.
var MapOrder = []string{"tap", "hold", "layer", "mode", "mods", "oneshot", "macro", "tapdance"}

// readableMods joins modifier names with "+", writing the combinations
// Ctrl+Shift+Alt+Gui and Ctrl+Shift+Alt as hyper and meh.
func readableMods(mods uint16) string {
	switch mods {
	case 0x0F:
		return "hyper"
	case 0x07:
		return "meh"
	}
	return strings.Join(ModNames(mods), "+")
}
