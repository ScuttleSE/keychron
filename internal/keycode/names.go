package keycode

import (
	"fmt"
	"sort"
	"strings"
)

// Category groups keycodes in the picker.
type Category string

const (
	CatLetters  Category = "Letters & numbers"
	CatFn       Category = "Function keys"
	CatSymbols  Category = "Symbols"
	CatEditing  Category = "Editing & navigation"
	CatMods     Category = "Modifiers"
	CatNumpad   Category = "Numpad"
	CatMedia    Category = "Media & system"
	CatRGB      Category = "Lighting"
	CatMouse    Category = "Mouse"
	CatKeyboard Category = "Keyboard control"
	CatOther    Category = "Other"
)

// Categories in display order.
var Categories = []Category{CatLetters, CatFn, CatSymbols, CatEditing, CatMods, CatNumpad, CatMedia, CatRGB, CatMouse, CatKeyboard, CatOther}

type info struct {
	friendly string
	desc     string
	cat      Category
}

var (
	infos      = map[uint16]info{}
	byFriendly = map[string]uint16{}
)

// Friendly names and descriptions. The first name is written to files;
// all names are accepted.
var table = []struct {
	qmk   string
	names string // space-separated friendly names
	desc  string
	cat   Category
}{
	{"KC_ESC", "esc escape", "Esc", CatEditing},
	{"KC_ENT", "enter return", "Enter", CatEditing},
	{"KC_TAB", "tab", "Tab", CatEditing},
	{"KC_BSPC", "backspace bksp", "Backspace", CatEditing},
	{"KC_SPC", "space spc", "Space", CatEditing},
	{"KC_DEL", "delete del", "Delete", CatEditing},
	{"KC_INS", "insert ins", "Insert", CatEditing},
	{"KC_HOME", "home", "Home", CatEditing},
	{"KC_END", "end", "End", CatEditing},
	{"KC_PGUP", "pageup pgup", "Page Up", CatEditing},
	{"KC_PGDN", "pagedown pgdn", "Page Down", CatEditing},
	{"KC_UP", "up", "Arrow Up", CatEditing},
	{"KC_DOWN", "down", "Arrow Down", CatEditing},
	{"KC_LEFT", "left", "Arrow Left", CatEditing},
	{"KC_RGHT", "right", "Arrow Right", CatEditing},
	{"KC_CAPS", "capslock caps", "Caps Lock", CatEditing},
	{"KC_PSCR", "printscreen prtsc", "Print Screen", CatEditing},
	{"KC_SCRL", "scrolllock", "Scroll Lock", CatEditing},
	{"KC_PAUS", "pause", "Pause", CatEditing},
	{"KC_APP", "menu app", "Menu (context menu)", CatEditing},
	{"KC_NUM", "numlock", "Num Lock", CatNumpad},

	{"KC_GRV", "grave backtick", "` (grave / § on ISO)", CatSymbols},
	{"KC_MINS", "minus", "- (minus)", CatSymbols},
	{"KC_EQL", "equal", "= (equal)", CatSymbols},
	{"KC_LBRC", "lbracket", "[ (left bracket)", CatSymbols},
	{"KC_RBRC", "rbracket", "] (right bracket)", CatSymbols},
	{"KC_BSLS", "backslash", "\\ (backslash, ANSI)", CatSymbols},
	{"KC_NUHS", "iso_hash", "# (ISO key left of Enter)", CatSymbols},
	{"KC_NUBS", "iso_backslash", "< > (ISO key right of Left Shift)", CatSymbols},
	{"KC_SCLN", "semicolon", "; (semicolon)", CatSymbols},
	{"KC_QUOT", "quote", "' (quote)", CatSymbols},
	{"KC_COMM", "comma", ", (comma)", CatSymbols},
	{"KC_DOT", "dot period", ". (dot)", CatSymbols},
	{"KC_SLSH", "slash", "/ (slash)", CatSymbols},

	{"KC_LCTL", "lctrl ctrl", "Left Ctrl", CatMods},
	{"KC_LSFT", "lshift shift", "Left Shift", CatMods},
	{"KC_LALT", "lalt alt", "Left Alt (Option)", CatMods},
	{"KC_LGUI", "lgui gui super win cmd", "Left Gui (Win / Cmd / Super)", CatMods},
	{"KC_RCTL", "rctrl", "Right Ctrl", CatMods},
	{"KC_RSFT", "rshift", "Right Shift", CatMods},
	{"KC_RALT", "ralt altgr", "Right Alt (AltGr)", CatMods},
	{"KC_RGUI", "rgui", "Right Gui (Win / Cmd / Super)", CatMods},

	{"KC_MUTE", "mute", "Mute", CatMedia},
	{"KC_VOLU", "vol+ volup", "Volume up", CatMedia},
	{"KC_VOLD", "vol- voldown", "Volume down", CatMedia},
	{"KC_MPLY", "play playpause", "Play / Pause", CatMedia},
	{"KC_MNXT", "next", "Next track", CatMedia},
	{"KC_MPRV", "prev previous", "Previous track", CatMedia},
	{"KC_MSTP", "stop", "Stop", CatMedia},
	{"KC_MFFD", "fastforward", "Fast forward", CatMedia},
	{"KC_MRWD", "rewind", "Rewind", CatMedia},
	{"KC_BRIU", "bright+", "Screen brightness up", CatMedia},
	{"KC_BRID", "bright-", "Screen brightness down", CatMedia},
	{"KC_CALC", "calculator", "Calculator", CatMedia},
	{"KC_MAIL", "mail", "Mail", CatMedia},
	{"KC_MYCM", "computer", "My Computer / file manager", CatMedia},
	{"KC_WSCH", "websearch", "Browser search", CatMedia},
	{"KC_WHOM", "webhome", "Browser home", CatMedia},
	{"KC_WBAK", "webback", "Browser back", CatMedia},
	{"KC_WFWD", "webforward", "Browser forward", CatMedia},
	{"KC_WREF", "webrefresh", "Browser refresh", CatMedia},
	{"KC_PWR", "power", "System power", CatMedia},
	{"KC_SLEP", "sleep", "System sleep", CatMedia},
	{"KC_WAKE", "wake", "System wake", CatMedia},
	{"KC_MCTL", "missioncontrol", "Mission Control (macOS)", CatMedia},
	{"KC_LPAD", "launchpad", "Launchpad (macOS)", CatMedia},

	{"RM_TOGG", "rgb_toggle", "RGB on/off", CatRGB},
	{"RM_ON", "rgb_on", "RGB on", CatRGB},
	{"RM_OFF", "rgb_off", "RGB off", CatRGB},
	{"RM_NEXT", "rgb_next", "RGB next effect", CatRGB},
	{"RM_PREV", "rgb_prev", "RGB previous effect", CatRGB},
	{"RM_VALU", "rgb_bright+", "RGB brightness up", CatRGB},
	{"RM_VALD", "rgb_bright-", "RGB brightness down", CatRGB},
	{"RM_HUEU", "rgb_hue+", "RGB hue up", CatRGB},
	{"RM_HUED", "rgb_hue-", "RGB hue down", CatRGB},
	{"RM_SATU", "rgb_sat+", "RGB saturation up", CatRGB},
	{"RM_SATD", "rgb_sat-", "RGB saturation down", CatRGB},
	{"RM_SPDU", "rgb_speed+", "RGB effect speed up", CatRGB},
	{"RM_SPDD", "rgb_speed-", "RGB effect speed down", CatRGB},

	{"MS_UP", "mouse_up", "Mouse up", CatMouse},
	{"MS_DOWN", "mouse_down", "Mouse down", CatMouse},
	{"MS_LEFT", "mouse_left", "Mouse left", CatMouse},
	{"MS_RGHT", "mouse_right", "Mouse right", CatMouse},
	{"MS_BTN1", "click", "Mouse left click", CatMouse},
	{"MS_BTN2", "rightclick", "Mouse right click", CatMouse},
	{"MS_BTN3", "middleclick", "Mouse middle click", CatMouse},
	{"MS_WHLU", "wheel_up", "Mouse wheel up", CatMouse},
	{"MS_WHLD", "wheel_down", "Mouse wheel down", CatMouse},
	{"MS_WHLL", "wheel_left", "Mouse wheel left", CatMouse},
	{"MS_WHLR", "wheel_right", "Mouse wheel right", CatMouse},

	{"QK_BOOT", "bootloader", "Enter bootloader (for flashing)", CatKeyboard},
	{"QK_RBT", "reboot", "Restart the keyboard", CatKeyboard},
	{"EE_CLR", "eeprom_clear", "Reset stored settings", CatKeyboard},
	{"NK_TOGG", "nkro_toggle", "N-key rollover on/off", CatKeyboard},
	{"CW_TOGG", "capsword", "Caps Word (caps until space)", CatKeyboard},
	{"QK_LEAD", "leader", "Leader key", CatKeyboard},
	{"QK_REP", "repeat", "Repeat last key", CatKeyboard},
	{"QK_LOCK", "keylock", "Hold the next key down", CatKeyboard},
	{"QK_GESC", "grave_esc", "Esc, or ` with Shift/Gui", CatKeyboard},
}

func init() {
	add := func(code uint16, names, desc string, cat Category) {
		ns := strings.Fields(names)
		infos[code] = info{friendly: ns[0], desc: desc, cat: cat}
		for _, n := range ns {
			byFriendly[n] = code
		}
	}
	for c := 'a'; c <= 'z'; c++ {
		add(byName["KC_"+strings.ToUpper(string(c))], string(c), strings.ToUpper(string(c)), CatLetters)
	}
	for i := 0; i <= 9; i++ {
		add(byName[fmt.Sprintf("KC_%d", i)], fmt.Sprint(i), fmt.Sprint(i), CatLetters)
		add(byName[fmt.Sprintf("KC_P%d", i)], fmt.Sprintf("num%d", i), fmt.Sprintf("Numpad %d", i), CatNumpad)
	}
	for i := 1; i <= 24; i++ {
		add(byName[fmt.Sprintf("KC_F%d", i)], fmt.Sprintf("f%d", i), fmt.Sprintf("F%d", i), CatFn)
	}
	for _, p := range []struct{ q, n, d string }{
		{"KC_PSLS", "num/", "Numpad /"}, {"KC_PAST", "num*", "Numpad *"}, {"KC_PMNS", "num-", "Numpad -"},
		{"KC_PPLS", "num+", "Numpad +"}, {"KC_PENT", "numenter", "Numpad Enter"}, {"KC_PDOT", "num.", "Numpad ."},
	} {
		add(byName[p.q], p.n, p.d, CatNumpad)
	}
	for _, t := range table {
		code, ok := byName[t.qmk]
		if !ok {
			panic("keycode table: unknown " + t.qmk)
		}
		add(code, t.names, t.desc, t.cat)
	}
	byFriendly["none"] = 0
	byFriendly["_______"] = 1
	byFriendly["transparent"] = 1
}

// FriendlyName returns the readable name for a plain keycode, or "".
func FriendlyName(code uint16) string {
	switch code {
	case 0:
		return "none"
	case 1:
		return "_______"
	}
	return infos[code].friendly
}

// KeyDescription returns a human description of a plain keycode.
func KeyDescription(code uint16) string {
	if i, ok := infos[code]; ok {
		return i.desc
	}
	if n, ok := preferred[code]; ok {
		return n
	}
	return fmt.Sprintf("0x%04X", code)
}

// CategoryOf returns the picker category of a plain keycode.
func CategoryOf(code uint16) Category {
	if i, ok := infos[code]; ok {
		return i.cat
	}
	return CatOther
}

// LookupKey finds a plain keycode by friendly or QMK name (case-insensitive
// for friendly names).
func LookupKey(name string) (uint16, bool) {
	if c, ok := byName[name]; ok {
		return c, true
	}
	c, ok := byFriendly[strings.ToLower(name)]
	return c, ok
}

// Key is a plain keycode for listing in pickers.
type Key struct {
	Code     uint16
	Name     string // QMK name
	Friendly string // may be empty
	Desc     string
	Cat      Category
}

// Keys returns all plain keycodes: described ones first by category, then
// the rest of QMK's keycodes as CatOther. If basicOnly, only codes usable
// in tap/hold and shortcuts (0x00-0xFF) are returned.
func Keys(basicOnly bool) []Key {
	var out []Key
	for code, name := range preferred {
		if code <= 1 || (code >= qkMacro && code <= qkMacroMax) || (basicOnly && code > 0xFF) {
			continue
		}
		out = append(out, Key{Code: code, Name: name, Friendly: FriendlyName(code), Desc: KeyDescription(code), Cat: CategoryOf(code)})
	}
	order := map[Category]int{}
	for i, c := range Categories {
		order[c] = i
	}
	sort.Slice(out, func(i, j int) bool {
		if order[out[i].Cat] != order[out[j].Cat] {
			return order[out[i].Cat] < order[out[j].Cat]
		}
		return out[i].Code < out[j].Code
	})
	return out
}
