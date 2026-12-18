package keycode

import (
	"strings"
)

var shortLabels = map[string]string{
	"KC_ESC": "Esc", "KC_ESCAPE": "Esc", "KC_BSPC": "Bksp", "KC_BACKSPACE": "Bksp", "KC_ENT": "Enter",
	"KC_ENTER": "Enter", "KC_TAB": "Tab", "KC_SPC": "Space", "KC_SPACE": "Space", "KC_CAPS": "Caps",
	"KC_CAPS_LOCK": "Caps", "KC_LSFT": "Shift", "KC_RSFT": "Shift", "KC_LCTL": "Ctrl", "KC_RCTL": "Ctrl",
	"KC_LALT": "Alt", "KC_RALT": "AltGr", "KC_ALGR": "AltGr", "KC_LOPT": "Opt", "KC_ROPT": "Opt",
	"KC_LGUI": "Gui", "KC_RGUI": "Gui", "KC_LCMD": "Cmd", "KC_RCMD": "Cmd", "KC_LWIN": "Win", "KC_RWIN": "Win",
	"KC_GRV": "`", "KC_MINS": "-", "KC_MINUS": "-", "KC_EQL": "=", "KC_EQUAL": "=", "KC_LBRC": "[", "KC_RBRC": "]",
	"KC_BSLS": "\\", "KC_NUHS": "#", "KC_NUBS": "<>", "KC_SCLN": ";", "KC_QUOT": "'", "KC_COMM": ",",
	"KC_DOT": ".", "KC_SLSH": "/", "KC_INS": "Ins", "KC_DEL": "Del", "KC_HOME": "Home", "KC_END": "End",
	"KC_PGUP": "PgUp", "KC_PGDN": "PgDn", "KC_PSCR": "PrtSc", "KC_SCRL": "ScrLk", "KC_PAUS": "Pause",
	"KC_UP": "↑", "KC_DOWN": "↓", "KC_LEFT": "←", "KC_RGHT": "→", "KC_RIGHT": "→", "KC_APP": "Menu",
	"KC_MUTE": "Mute", "KC_VOLU": "Vol+", "KC_VOLD": "Vol-", "KC_MPLY": "Play", "KC_MNXT": "Next",
	"KC_MPRV": "Prev", "KC_MSTP": "Stop", "KC_BRIU": "Bri+", "KC_BRID": "Bri-",
	"KC_NO": "", "XXXXXXX": "", "KC_TRNS": "", "KC_TRANSPARENT": "", "_______": "",
	"RM_TOGG": "RGB", "RM_NEXT": "RGB>", "RM_PREV": "RGB<", "RM_VALU": "Bri+", "RM_VALD": "Bri-",
	"RM_HUEU": "Hue+", "RM_HUED": "Hue-", "RM_SATU": "Sat+", "RM_SATD": "Sat-", "RM_SPDU": "Spd+",
	"RM_SPDD": "Spd-", "RM_ON": "RGB1", "RM_OFF": "RGB0", "NK_TOGG": "NKRO", "QK_BOOT": "Boot",
	"EE_CLR": "EEClr", "QK_LEAD": "Lead", "CW_TOGG": "CapsW", "QK_GESC": "GEsc", "QK_REP": "Rep",
}

// Label returns a short display label for a keycode expression, at most
// width runes.
func Label(kc string, width int) string {
	s, ok := shortLabels[kc]
	if !ok {
		s = kc
		if open := strings.IndexByte(kc, '('); open > 0 && strings.HasSuffix(kc, ")") {
			fn := kc[:open]
			args := strings.Split(kc[open+1:len(kc)-1], ",")
			last := strings.TrimSpace(args[len(args)-1])
			switch {
			case len(args) == 1 && (fn == "MO" || fn == "TG" || fn == "TO" || fn == "TT" || fn == "DF" || fn == "OSL"):
				// Layer names like mac_fn are shown by their last part.
				s = fn + " " + last[strings.LastIndexByte(last, '_')+1:]
			case strings.HasSuffix(fn, "_T") || fn == "MT" || fn == "LT":
				s = Label(last, width) + "*"
			default:
				s = fn + "+" + Label(last, width)
			}
		} else {
			s = strings.TrimPrefix(s, "KC_")
		}
	}
	r := []rune(s)
	if len(r) > width {
		if width <= 1 {
			return string(r[:width])
		}
		return string(r[:width-1]) + "…"
	}
	return s
}
