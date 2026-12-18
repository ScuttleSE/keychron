package keycode

import (
	"fmt"
	"strings"
)

// Kind is what a key does, in user terms.
type Kind int

const (
	KindNone        Kind = iota // does nothing
	KindTransparent             // falls through to the layer below
	KindKey                     // a single keycode (letter, media key, RGB control...)
	KindShortcut                // modifiers + key, e.g. Ctrl+Shift+T
	KindModTap                  // tap for a key, hold for modifiers
	KindLayerTap                // tap for a key, hold for a layer
	KindLayer                   // layer switching
	KindOneShotMod              // modifiers for the next key only
	KindLayerMod                // hold for a layer with modifiers
	KindTapDance                // tap dance
	KindMacro                   // runs a macro
	KindOther                   // anything else; shown as QMK
)

// Layer modes for KindLayer, in the order shown to users.
var LayerModes = []string{"hold", "toggle", "to", "tap-toggle", "oneshot", "default"}

var layerModeBase = map[string]uint16{
	"hold": qkMomentary, "toggle": qkToggleLayer, "to": qkTo,
	"tap-toggle": qkLayerTapTog, "oneshot": qkOneShotLayer, "default": qkDefLayer,
	"persistent-default": qkPersistentDef,
}

// Action is a structured view of a keycode.
type Action struct {
	Kind  Kind
	Key   uint16 // KindKey, KindShortcut, KindModTap, KindLayerTap: the key
	Mods  uint16 // 5-bit modifier mask (bit 4 = right hand)
	Layer int
	Mode  string // KindLayer: one of LayerModes
	N     int    // KindTapDance: index
	code  uint16 // KindOther
}

// Analyze turns a keycode into an Action.
func Analyze(code uint16) Action {
	switch {
	case code == 0x0000:
		return Action{Kind: KindNone}
	case code == 0x0001:
		return Action{Kind: KindTransparent}
	case code >= qkMods && code <= qkModsMax:
		return Action{Kind: KindShortcut, Mods: code >> 8 & 0x1F, Key: code & 0xFF}
	case code >= qkModTap && code <= qkModTapMax:
		return Action{Kind: KindModTap, Mods: code >> 8 & 0x1F, Key: code & 0xFF}
	case code >= qkLayerTap && code <= qkLayerTapMax:
		return Action{Kind: KindLayerTap, Layer: int(code >> 8 & 0xF), Key: code & 0xFF}
	case code >= qkLayerMod && code <= qkLayerModMax:
		return Action{Kind: KindLayerMod, Layer: int(code >> 5 & 0xF), Mods: code & 0x1F}
	case code >= qkOneShotMod && code < qkLayerTapTog:
		return Action{Kind: KindOneShotMod, Mods: code & 0x1F}
	case code >= qkTo && code <= qkPersistentDef+0x1F:
		base := code &^ 0x1F
		for mode, b := range layerModeBase {
			if b == base {
				return Action{Kind: KindLayer, Mode: mode, Layer: int(code & 0x1F)}
			}
		}
	case code >= qkTapDance && code <= qkTapDanceMax:
		return Action{Kind: KindTapDance, N: int(code & 0xFF)}
	case code >= qkMacro && code <= qkMacroMax:
		return Action{Kind: KindMacro, N: int(code - qkMacro)}
	}
	if _, ok := preferred[code]; ok {
		return Action{Kind: KindKey, Key: code}
	}
	return Action{Kind: KindOther, code: code}
}

// Code returns the 16-bit keycode for the action.
func (a Action) Code() uint16 {
	switch a.Kind {
	case KindNone:
		return 0
	case KindTransparent:
		return 1
	case KindKey:
		return a.Key
	case KindShortcut:
		return a.Mods<<8 | a.Key&0xFF
	case KindModTap:
		return qkModTap | a.Mods<<8 | a.Key&0xFF
	case KindLayerTap:
		return qkLayerTap | uint16(a.Layer&0xF)<<8 | a.Key&0xFF
	case KindLayerMod:
		return qkLayerMod | uint16(a.Layer&0xF)<<5 | a.Mods&0x1F
	case KindOneShotMod:
		return qkOneShotMod | a.Mods&0x1F
	case KindLayer:
		return layerModeBase[a.Mode] | uint16(a.Layer&0x1F)
	case KindTapDance:
		return qkTapDance | uint16(a.N&0xFF)
	case KindMacro:
		return qkMacro + uint16(a.N&0x7F)
	}
	return a.code
}

// Expr returns the QMK expression for the action.
func (a Action) Expr(ctx Context) string { return Decode(a.Code(), ctx) }

// AnalyzeExpr encodes expr and analyzes it.
func AnalyzeExpr(expr string, ctx Context) (Action, error) {
	code, err := Encode(expr, ctx)
	if err != nil {
		return Action{}, err
	}
	return Analyze(code), nil
}

// ModNames returns modifier names for a mask, e.g. ["ctrl", "shift"] or
// ["rctrl"] for right-hand modifiers.
func ModNames(mask uint16) []string {
	prefix := ""
	if mask&0x10 != 0 {
		prefix = "r"
	}
	var out []string
	for i, n := range []string{"ctrl", "shift", "alt", "gui"} {
		if mask&(1<<i) != 0 {
			out = append(out, prefix+n)
		}
	}
	return out
}

// ParseMods parses "ctrl+shift" style modifier names into a mask.
func ParseMods(s string) (uint16, error) {
	var m uint16
	right := -1
	for _, p := range strings.Split(s, "+") {
		v, ok := modWords[strings.ToLower(strings.TrimSpace(p))]
		if !ok {
			return 0, fmt.Errorf("unknown modifier %q", p)
		}
		r := int(v >> 4)
		if right >= 0 && r != right && v != 0x0F && v != 0x07 {
			return 0, fmt.Errorf("%q mixes left and right modifiers", s)
		}
		right = r
		m |= v
	}
	return m, nil
}

var modWords = map[string]uint16{
	"ctrl": 0x01, "control": 0x01, "lctrl": 0x01, "shift": 0x02, "lshift": 0x02,
	"alt": 0x04, "lalt": 0x04, "opt": 0x04, "option": 0x04, "lopt": 0x04,
	"gui": 0x08, "lgui": 0x08, "cmd": 0x08, "lcmd": 0x08, "win": 0x08, "lwin": 0x08, "super": 0x08,
	"rctrl": 0x11, "rshift": 0x12, "ralt": 0x14, "altgr": 0x14, "ropt": 0x14,
	"rgui": 0x18, "rcmd": 0x18, "rwin": 0x18,
	"hyper": 0x0F, "meh": 0x07,
}

func modsHuman(mask uint16) string {
	switch mask {
	case 0x0F:
		return "Hyper (Ctrl+Shift+Alt+Gui)"
	case 0x07:
		return "Meh (Ctrl+Shift+Alt)"
	}
	var parts []string
	for _, n := range ModNames(mask) {
		right := strings.HasPrefix(n, "r") && mask&0x10 != 0
		n = strings.TrimPrefix(n, "r")
		h := map[string]string{"ctrl": "Ctrl", "shift": "Shift", "alt": "Alt", "gui": "Gui"}[n]
		if right {
			h = "Right " + h
		}
		parts = append(parts, h)
	}
	return strings.Join(parts, "+")
}

func modsShort(mask uint16) string {
	switch mask {
	case 0x0F:
		return "Hyp"
	case 0x07:
		return "Meh"
	}
	var s string
	for i, n := range []string{"C", "S", "A", "G"} {
		if mask&(1<<i) != 0 {
			s += n
		}
	}
	if len(s) == 1 {
		s = map[string]string{"C": "Ctl", "S": "Sft", "A": "Alt", "G": "Gui"}[s]
	}
	return s
}

// Describe returns a plain-language description of the action.
func (a Action) Describe(ctx Context) string {
	layer := ctx.layerName(uint16(a.Layer))
	switch a.Kind {
	case KindNone:
		return "Nothing (disabled)"
	case KindTransparent:
		return "Same as the layer below"
	case KindKey:
		return KeyDescription(a.Key)
	case KindShortcut:
		if a.Key == 0 {
			return modsHuman(a.Mods)
		}
		return modsHuman(a.Mods) + "+" + KeyDescription(a.Key)
	case KindModTap:
		return "Tap: " + KeyDescription(a.Key) + " · Hold: " + modsHuman(a.Mods)
	case KindLayerTap:
		return "Tap: " + KeyDescription(a.Key) + " · Hold: layer " + layer
	case KindLayerMod:
		return "Hold: layer " + layer + " with " + modsHuman(a.Mods)
	case KindOneShotMod:
		return modsHuman(a.Mods) + " for the next key only"
	case KindLayer:
		switch a.Mode {
		case "hold":
			return "Hold: layer " + layer
		case "toggle":
			return "Press: turn layer " + layer + " on/off"
		case "to":
			return "Press: switch to layer " + layer
		case "tap-toggle":
			return "Hold: layer " + layer + " · Tap 5 times: lock it on"
		case "oneshot":
			return "Press: layer " + layer + " for the next key only"
		case "default":
			return "Press: make " + layer + " the default layer"
		case "persistent-default":
			return "Press: make " + layer + " the default layer (saved)"
		}
	case KindTapDance:
		return "Tap dance " + ctx.tapDanceName(a.N)
	case KindMacro:
		return "Macro " + ctx.macroName(a.N)
	}
	return Decode(a.Code(), ctx)
}

var modSymbols = []string{"⌃", "⇧", "⌥", "◆"} // ctrl, shift, alt, gui

func modsSymbols(mask uint16) string {
	var s string
	for i, sym := range modSymbols {
		if mask&(1<<i) != 0 {
			s += sym
		}
	}
	return s
}

// Keycap returns the label for the middle of a keycap and a short note for
// its top edge (what holding does, or the layer mode), each cut to width.
func (a Action) Keycap(ctx Context, width int) (label, note string) {
	layer := ctx.layerName(uint16(a.Layer))
	if i := strings.LastIndexByte(layer, '_'); i >= 0 && i < len(layer)-1 {
		layer = layer[i+1:]
	}
	key := func() string { return Label(preferred[a.Key], width) }
	switch a.Kind {
	case KindNone, KindTransparent:
	case KindKey:
		label = key()
	case KindShortcut:
		label = modsSymbols(a.Mods) + key()
	case KindModTap:
		label, note = key(), modsShort(a.Mods)
	case KindLayerTap:
		label, note = key(), layer
	case KindLayer:
		label = layer
		note = map[string]string{"hold": "hold", "toggle": "tog", "to": "to", "tap-toggle": "TT", "oneshot": "1×", "default": "def", "persistent-default": "def"}[a.Mode]
	case KindLayerMod:
		label, note = layer, modsShort(a.Mods)
	case KindOneShotMod:
		label, note = modsShort(a.Mods), "1×"
	case KindMacro:
		label, note = ctx.macroName(a.N), "mac"
	case KindTapDance:
		label, note = ctx.tapDanceName(a.N), "TD"
	default:
		label = Label(Decode(a.Code(), ctx), width)
	}
	return cut(label, width), cut(note, width)
}

func cut(s string, width int) string {
	r := []rune(s)
	if len(r) <= width {
		return s
	}
	if width <= 1 {
		return string(r[:max(width, 0)])
	}
	return string(r[:width-1]) + "…"
}
