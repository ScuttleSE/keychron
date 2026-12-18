// Package keycode parses, validates, encodes and decodes QMK keycode
// expressions such as KC_A, _______, MO(1), LT(2, KC_SPC), LCTL_T(KC_ESC)
// or LSFT(KC_1). Plain names come from QMK's keycodes.h (codes_gen.go).
package keycode

//go:generate go run ./gen -qmk ${HOME}/.cache/keychron/qmk_firmware -o codes_gen.go

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

var (
	byName    = map[string]uint16{}
	preferred = map[uint16]string{} // display name per code
)

func init() {
	canonical := map[uint16]bool{}
	for _, n := range codeNames {
		byName[n.Name] = n.Code
		switch {
		case !canonical[n.Code]:
			canonical[n.Code] = true
			preferred[n.Code] = n.Name
		case preferred[n.Code] == firstOf(n.Code):
			// First alias wins over the long canonical name (KC_ESCAPE -> KC_ESC).
			preferred[n.Code] = n.Name
		}
	}
	preferred[0x0000] = "KC_NO"
	preferred[0x0001] = "_______"
	// Modifier-only keys from quantum_keycodes.h, not in keycodes.h.
	for code, n := range modOnly {
		byName[n], preferred[code] = code, n
	}
}

// modOnly holds the modifier-only keycodes, e.g. KC_HYPR = HYPR(KC_NO).
var modOnly = map[uint16]string{0x0F00: "KC_HYPR", 0x0700: "KC_MEH"}

func firstOf(code uint16) string {
	for _, n := range codeNames {
		if n.Code == code {
			return n.Name
		}
	}
	return ""
}

// Ranges and bit layouts from quantum/keycodes.h and quantum_keycodes.h.
const (
	qkMods          = 0x0100
	qkModsMax       = 0x1FFF
	qkModTap        = 0x2000
	qkModTapMax     = 0x3FFF
	qkLayerTap      = 0x4000
	qkLayerTapMax   = 0x4FFF
	qkLayerMod      = 0x5000
	qkLayerModMax   = 0x51FF
	qkTo            = 0x5200
	qkMomentary     = 0x5220
	qkDefLayer      = 0x5240
	qkToggleLayer   = 0x5260
	qkOneShotLayer  = 0x5280
	qkOneShotMod    = 0x52A0
	qkLayerTapTog   = 0x52C0
	qkPersistentDef = 0x52E0
	qkTapDance      = 0x5700
	qkTapDanceMax   = 0x57FF
	qkMacro         = 0x7700
	qkMacroMax      = 0x777F
)

// 5-bit modifier masks: bit 0 ctrl, 1 shift, 2 alt, 3 gui, 4 right hand.
var modMasks = map[string]uint16{
	"MOD_LCTL": 0x01, "MOD_LSFT": 0x02, "MOD_LALT": 0x04, "MOD_LGUI": 0x08,
	"MOD_RCTL": 0x11, "MOD_RSFT": 0x12, "MOD_RALT": 0x14, "MOD_RGUI": 0x18,
	"MOD_HYPR": 0x0F, "MOD_MEH": 0x07,
}

// Modifier-wrapping functions FN(kc) and their masks.
var modFuncs = map[string]uint16{
	"LCTL": 0x01, "LSFT": 0x02, "LALT": 0x04, "LGUI": 0x08,
	"RCTL": 0x11, "RSFT": 0x12, "RALT": 0x14, "RGUI": 0x18,
	"LOPT": 0x04, "ROPT": 0x14, "LCMD": 0x08, "RCMD": 0x18, "LWIN": 0x08, "RWIN": 0x18,
	"C": 0x01, "S": 0x02, "A": 0x04, "G": 0x08, "HYPR": 0x0F, "MEH": 0x07,
	"LCS": 0x03, "LCA": 0x05, "LCG": 0x09, "LSA": 0x06, "LSG": 0x0A, "LAG": 0x0C,
	"RCS": 0x13, "RCA": 0x15, "RSA": 0x16, "RAG": 0x1C, "LCAG": 0x0D, "SGUI": 0x0A, "LSAG": 0x0E,
}

// Mod-tap shorthands FN_T(kc) and their masks.
var modTaps = map[string]uint16{
	"LCTL_T": 0x01, "LSFT_T": 0x02, "LALT_T": 0x04, "LGUI_T": 0x08,
	"RCTL_T": 0x11, "RSFT_T": 0x12, "RALT_T": 0x14, "RGUI_T": 0x18,
	"LOPT_T": 0x04, "ROPT_T": 0x14, "LCMD_T": 0x08, "RCMD_T": 0x18, "LWIN_T": 0x08, "RWIN_T": 0x18,
	"CTL_T": 0x01, "SFT_T": 0x02, "ALT_T": 0x04, "GUI_T": 0x08, "OPT_T": 0x04, "CMD_T": 0x08, "WIN_T": 0x08,
	"HYPR_T": 0x0F, "MEH_T": 0x07, "ALL_T": 0x0F, "C_S_T": 0x03, "LCS_T": 0x03, "LCA_T": 0x05,
	"LSA_T": 0x06, "RCS_T": 0x13, "SGUI_T": 0x0A, "LCAG_T": 0x0D,
}

// Layer functions taking one layer argument, and their bases.
var layerFuncs = map[string]uint16{
	"TO": qkTo, "MO": qkMomentary, "DF": qkDefLayer, "TG": qkToggleLayer,
	"OSL": qkOneShotLayer, "TT": qkLayerTapTog, "PDF": qkPersistentDef,
}

// Canonical names used when decoding.
var (
	decodeMod = map[uint16]string{
		0x01: "LCTL", 0x02: "LSFT", 0x04: "LALT", 0x08: "LGUI",
		0x11: "RCTL", 0x12: "RSFT", 0x14: "RALT", 0x18: "RGUI",
		0x0F: "HYPR", 0x07: "MEH",
	}
	decodeModTap = map[uint16]string{
		0x01: "LCTL_T", 0x02: "LSFT_T", 0x04: "LALT_T", 0x08: "LGUI_T",
		0x11: "RCTL_T", 0x12: "RSFT_T", 0x14: "RALT_T", 0x18: "RGUI_T",
		0x0F: "HYPR_T", 0x07: "MEH_T",
	}
	decodeLayer = map[uint16]string{}
)

func init() {
	for n, b := range layerFuncs {
		decodeLayer[b] = n
	}
}

// Context provides information needed to resolve symbolic arguments.
type Context struct {
	Layers        []string // layer names; index is layer number
	Macros        int      // number of defined macros (QK_MACRO_n)
	TapDances     int      // number of defined tap dances (TD(n))
	MacroNames    []string // optional names; index is macro number
	TapDanceNames []string // optional names; index is tap dance number
}

func nameAt(names []string, n int) string {
	if n < len(names) && names[n] != "" {
		return names[n]
	}
	return strconv.Itoa(n)
}

func (c Context) macroName(n int) string    { return nameAt(c.MacroNames, n) }
func (c Context) tapDanceName(n int) string { return nameAt(c.TapDanceNames, n) }

// indexOf resolves a name or number against names, limited to n entries.
func indexOf(arg string, names []string, n int, what string) (int, error) {
	if i, err := strconv.Atoi(arg); err == nil {
		if i < 0 || i >= n {
			return 0, fmt.Errorf("%s %d is not defined (have %d)", what, i, n)
		}
		return i, nil
	}
	for i, nm := range names {
		if nm == arg {
			return i, nil
		}
	}
	return 0, fmt.Errorf("unknown %s %q", what, arg)
}

func (c Context) layer(arg string, limit int) (uint16, error) {
	n, err := strconv.Atoi(arg)
	if err != nil {
		n = -1
		for i, l := range c.Layers {
			if strings.EqualFold(l, arg) {
				n = i
			}
		}
		if n < 0 {
			return 0, fmt.Errorf("unknown layer %q", arg)
		}
	}
	if n < 0 || n >= len(c.Layers) {
		return 0, fmt.Errorf("layer %d out of range (have %d layers)", n, len(c.Layers))
	}
	if n >= limit {
		return 0, fmt.Errorf("layer %d cannot be used here (max %d)", n, limit-1)
	}
	return uint16(n), nil
}

func (c Context) layerName(n uint16) string {
	if int(n) < len(c.Layers) {
		return c.Layers[n]
	}
	return strconv.Itoa(int(n))
}

// Validate checks that expr is a valid keycode expression in ctx.
func Validate(expr string, ctx Context) error {
	_, err := Encode(expr, ctx)
	return err
}

// Encode converts an expression to its 16-bit keycode.
func Encode(expr string, ctx Context) (uint16, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return 0, fmt.Errorf("empty keycode")
	}
	fn, args, isCall, err := split(expr)
	if err != nil {
		return 0, err
	}
	if !isCall {
		v, ok := byName[expr]
		if !ok {
			return 0, fmt.Errorf("unknown keycode %q", expr)
		}
		if v >= qkMacro && v <= qkMacroMax && int(v-qkMacro) >= ctx.Macros {
			return 0, fmt.Errorf("macro %d is not defined (have %d)", v-qkMacro, ctx.Macros)
		}
		return v, nil
	}
	want := func(n int) error {
		if len(args) != n {
			return fmt.Errorf("%s takes %d argument(s), got %d", fn, n, len(args))
		}
		return nil
	}
	if base, ok := layerFuncs[fn]; ok {
		if err := want(1); err != nil {
			return 0, err
		}
		l, err := ctx.layer(args[0], 32)
		return base | l, err
	}
	switch fn {
	case "LT":
		if err := want(2); err != nil {
			return 0, err
		}
		l, err := ctx.layer(args[0], 16)
		if err != nil {
			return 0, err
		}
		kc, err := basic(args[1], fn)
		return qkLayerTap | l<<8 | kc, err
	case "LM":
		if err := want(2); err != nil {
			return 0, err
		}
		l, err := ctx.layer(args[0], 16)
		if err != nil {
			return 0, err
		}
		m, err := modMask(args[1])
		return qkLayerMod | l<<5 | m, err
	case "MT":
		if err := want(2); err != nil {
			return 0, err
		}
		m, err := modMask(args[0])
		if err != nil {
			return 0, err
		}
		kc, err := basic(args[1], fn)
		return qkModTap | m<<8 | kc, err
	case "OSM":
		if err := want(1); err != nil {
			return 0, err
		}
		m, err := modMask(args[0])
		return qkOneShotMod | m, err
	case "TD":
		if err := want(1); err != nil {
			return 0, err
		}
		n, err := indexOf(args[0], ctx.TapDanceNames, ctx.TapDances, "tap dance")
		return qkTapDance | uint16(n), err
	}
	if m, ok := modTaps[fn]; ok {
		if err := want(1); err != nil {
			return 0, err
		}
		kc, err := basic(args[0], fn)
		return qkModTap | m<<8 | kc, err
	}
	if m, ok := modFuncs[fn]; ok {
		if err := want(1); err != nil {
			return 0, err
		}
		// Modifier wrappers nest, e.g. LCTL(LSFT(KC_A)).
		if inner, _, call, _ := split(args[0]); call {
			if _, ok := modFuncs[inner]; ok {
				v, err := Encode(args[0], ctx)
				return v | m<<8, err
			}
		}
		kc, err := basic(args[0], fn)
		return m<<8 | kc, err
	}
	return 0, fmt.Errorf("unknown function %s()", fn)
}

// Decode converts a 16-bit keycode to an expression, using layer names
// from ctx where possible. Unknown codes are returned as hex.
func Decode(code uint16, ctx Context) string {
	switch {
	case code <= 0xFF:
		if n, ok := preferred[code]; ok {
			return n
		}
	case code >= qkMods && code <= qkModsMax:
		m, kc := code>>8&0x1F, code&0xFF
		if n, ok := modOnly[code]; ok {
			return n
		}
		if n, ok := decodeMod[m]; ok {
			return n + "(" + Decode(kc, ctx) + ")"
		}
		// Nest one wrapper per modifier, e.g. LCTL(LSFT(KC_A)).
		right := m & 0x10
		inner := Decode(kc, ctx)
		for _, bit := range []uint16{0x08, 0x04, 0x02, 0x01} {
			if m&bit != 0 {
				inner = decodeMod[bit|right] + "(" + inner + ")"
			}
		}
		return inner
	case code >= qkModTap && code <= qkModTapMax:
		m, kc := code>>8&0x1F, code&0xFF
		if n, ok := decodeModTap[m]; ok {
			return n + "(" + Decode(kc, ctx) + ")"
		}
		return "MT(" + maskExpr(m) + ", " + Decode(kc, ctx) + ")"
	case code >= qkLayerTap && code <= qkLayerTapMax:
		return fmt.Sprintf("LT(%s, %s)", ctx.layerName(code>>8&0xF), Decode(code&0xFF, ctx))
	case code >= qkLayerMod && code <= qkLayerModMax:
		return fmt.Sprintf("LM(%s, %s)", ctx.layerName(code>>5&0xF), maskExpr(code&0x1F))
	case code >= qkTo && code < qkOneShotMod || code >= qkLayerTapTog && code <= qkPersistentDef+0x1F:
		base := code &^ 0x1F
		return fmt.Sprintf("%s(%s)", decodeLayer[base], ctx.layerName(code&0x1F))
	case code >= qkOneShotMod && code < qkLayerTapTog:
		return "OSM(" + maskExpr(code&0x1F) + ")"
	case code >= qkTapDance && code <= qkTapDanceMax:
		return fmt.Sprintf("TD(%s)", ctx.tapDanceName(int(code&0xFF)))
	default:
		if n, ok := preferred[code]; ok {
			return n
		}
	}
	return fmt.Sprintf("0x%04X", code)
}

func maskExpr(m uint16) string {
	for _, n := range []string{"MOD_HYPR", "MOD_MEH"} {
		if modMasks[n] == m {
			return n
		}
	}
	right := m & 0x10
	var parts []string
	for i, n := range []string{"CTL", "SFT", "ALT", "GUI"} {
		if m&(1<<i) != 0 {
			side := "L"
			if right != 0 {
				side = "R"
			}
			parts = append(parts, "MOD_"+side+n)
		}
	}
	return strings.Join(parts, " | ")
}

func basic(kc, fn string) (uint16, error) {
	v, ok := byName[kc]
	if !ok || v > 0xFF {
		return 0, fmt.Errorf("%s(): %q is not a basic keycode", fn, kc)
	}
	return v, nil
}

func modMask(s string) (uint16, error) {
	var m uint16
	right := -1
	for _, p := range strings.Split(s, "|") {
		v, ok := modMasks[strings.TrimSpace(p)]
		if !ok {
			return 0, fmt.Errorf("invalid modifier mask %q", s)
		}
		r := int(v >> 4)
		if right >= 0 && r != right {
			return 0, fmt.Errorf("modifier mask %q mixes left and right modifiers", s)
		}
		right = r
		m |= v
	}
	return m, nil
}

// split parses "FN(a, b)" into FN and its top-level arguments.
func split(expr string) (fn string, args []string, isCall bool, err error) {
	open := strings.IndexByte(expr, '(')
	if open < 0 {
		return expr, nil, false, nil
	}
	if !strings.HasSuffix(expr, ")") {
		return "", nil, false, fmt.Errorf("unbalanced parentheses in %q", expr)
	}
	fn = strings.TrimSpace(expr[:open])
	body := expr[open+1 : len(expr)-1]
	depth, start := 0, 0
	for i, r := range body {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				return "", nil, false, fmt.Errorf("unbalanced parentheses in %q", expr)
			}
		case ',':
			if depth == 0 {
				args = append(args, strings.TrimSpace(body[start:i]))
				start = i + 1
			}
		}
	}
	if depth != 0 {
		return "", nil, false, fmt.Errorf("unbalanced parentheses in %q", expr)
	}
	args = append(args, strings.TrimSpace(body[start:]))
	return fn, args, true, nil
}

// Names returns the preferred name of every plain keycode, sorted.
func Names() []string {
	seen := map[string]bool{}
	var out []string
	for code, n := range preferred {
		if !seen[n] && !(code >= qkMacro && code <= qkMacroMax) {
			seen[n] = true
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

// Templates returns example expressions for the function keycodes, using
// layer as the example layer name.
func Templates(layer string) []string {
	return []string{
		"MO(" + layer + ")", "TG(" + layer + ")", "TO(" + layer + ")", "TT(" + layer + ")",
		"OSL(" + layer + ")", "DF(" + layer + ")", "LT(" + layer + ", KC_SPC)",
		"LCTL_T(KC_ESC)", "LSFT_T(KC_A)", "LALT_T(KC_A)", "LGUI_T(KC_A)",
		"MT(MOD_LCTL | MOD_LSFT, KC_A)", "LCTL(KC_C)", "LSFT(KC_1)", "OSM(MOD_LSFT)",
	}
}
