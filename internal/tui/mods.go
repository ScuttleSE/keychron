package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ScuttleSE/keychron/internal/keycode"
)

// modsPicker chooses a modifier combination with checkboxes.
type modsPicker struct {
	title  string
	mods   uint16 // bits 0-3 ctrl, shift, alt, gui
	right  bool
	cursor int
	err    string
}

var modRows = []struct {
	name, key string
}{{"Ctrl", "c"}, {"Shift", "s"}, {"Alt (Option)", "a"}, {"Gui (Win / Cmd / Super)", "g"}}

func newModsPicker(title string, current uint16) *modsPicker {
	return &modsPicker{title: title, mods: current & 0x0F, right: current&0x10 != 0}
}

func (p *modsPicker) mask() uint16 {
	m := p.mods
	if p.right {
		m |= 0x10
	}
	return m
}

// click toggles row i.
func (p *modsPicker) click(i int) {
	p.cursor = i
	if i < 4 {
		p.mods ^= 1 << i
	} else {
		p.right = !p.right
	}
	p.err = ""
}

func (p *modsPicker) update(msg tea.KeyMsg) (mask uint16, done, cancelled bool) {
	p.err = ""
	toggle := func(i int) {
		if i < 4 {
			p.mods ^= 1 << i
		} else {
			p.right = !p.right
		}
	}
	switch msg.String() {
	case "esc", "ctrl+c":
		return 0, false, true
	case "enter":
		if p.mods == 0 {
			p.err = "choose at least one modifier"
			return 0, false, false
		}
		return p.mask(), true, false
	case "up", "k":
		p.cursor = max(0, p.cursor-1)
	case "down", "j":
		p.cursor = min(4, p.cursor+1)
	case " ", "x":
		toggle(p.cursor)
	case "c":
		toggle(0)
	case "s":
		toggle(1)
	case "a":
		toggle(2)
	case "g":
		toggle(3)
	case "r":
		toggle(4)
	}
	return 0, false, false
}

func (p *modsPicker) view(z *zones) string {
	var b strings.Builder
	b.WriteString(promptStyle.Render(p.title) + "\n\n")
	box := func(on bool) string {
		if on {
			return "[x]"
		}
		return "[ ]"
	}
	for i, r := range modRows {
		line := fmt.Sprintf("%s %s  (%s)", box(p.mods&(1<<i) != 0), r.name, r.key)
		if i == p.cursor {
			line = selStyle.Render(line)
		}
		b.WriteString(z.mark(fmt.Sprintf("mod:%d", i), line) + "\n")
	}
	line := fmt.Sprintf("%s use the right-hand modifiers  (r)", box(p.right))
	if p.cursor == 4 {
		line = selStyle.Render(line)
	}
	b.WriteString(z.mark("mod:4", line) + "\n\n")
	if p.err != "" {
		b.WriteString(errStyle.Render(p.err) + "\n")
	} else {
		b.WriteString(dimStyle.Render("click, space or letter toggles") + "\n")
	}
	b.WriteString(button(z, "w:ok", "enter continue") + " " + button(z, "w:back", "esc back"))
	return boxStyle.Render(b.String())
}

// usShifted maps shifted US-layout symbols to the key that produces them.
var usShifted = map[rune]rune{
	'!': '1', '@': '2', '#': '3', '$': '4', '%': '5', '^': '6', '&': '7', '*': '8', '(': '9', ')': '0',
	'_': '-', '+': '=', '{': '[', '}': ']', ':': ';', '"': '\'', '<': ',', '>': '.', '?': '/', '~': '`', '|': '\\',
}

var symbolKeys = map[rune]string{
	'-': "KC_MINS", '=': "KC_EQL", '[': "KC_LBRC", ']': "KC_RBRC", ';': "KC_SCLN", '\'': "KC_QUOT",
	',': "KC_COMM", '.': "KC_DOT", '/': "KC_SLSH", '`': "KC_GRV", '\\': "KC_BSLS",
}

var specialKeys = map[tea.KeyType]string{
	tea.KeyEnter: "KC_ENT", tea.KeyTab: "KC_TAB", tea.KeyEsc: "KC_ESC", tea.KeyBackspace: "KC_BSPC",
	tea.KeyDelete: "KC_DEL", tea.KeyInsert: "KC_INS", tea.KeyHome: "KC_HOME", tea.KeyEnd: "KC_END",
	tea.KeyPgUp: "KC_PGUP", tea.KeyPgDown: "KC_PGDN", tea.KeyUp: "KC_UP", tea.KeyDown: "KC_DOWN",
	tea.KeyLeft: "KC_LEFT", tea.KeyRight: "KC_RGHT", tea.KeySpace: "KC_SPC",
	tea.KeyF1: "KC_F1", tea.KeyF2: "KC_F2", tea.KeyF3: "KC_F3", tea.KeyF4: "KC_F4", tea.KeyF5: "KC_F5",
	tea.KeyF6: "KC_F6", tea.KeyF7: "KC_F7", tea.KeyF8: "KC_F8", tea.KeyF9: "KC_F9", tea.KeyF10: "KC_F10",
	tea.KeyF11: "KC_F11", tea.KeyF12: "KC_F12", tea.KeyShiftTab: "KC_TAB",
	tea.KeyCtrlUp: "KC_UP", tea.KeyCtrlDown: "KC_DOWN", tea.KeyCtrlLeft: "KC_LEFT", tea.KeyCtrlRight: "KC_RGHT",
	tea.KeyShiftUp: "KC_UP", tea.KeyShiftDown: "KC_DOWN", tea.KeyShiftLeft: "KC_LEFT", tea.KeyShiftRight: "KC_RGHT",
}

// captureKey maps a terminal key press to a QMK keycode name. The terminal
// reports characters, not physical keys, so symbols are mapped as on a US
// layout and keys like modifiers on their own cannot be detected.
func captureKey(msg tea.KeyMsg) (string, error) {
	if n, ok := specialKeys[msg.Type]; ok {
		return n, nil
	}
	// ctrl+letter arrives as a control code: map back to the letter.
	if msg.Type >= tea.KeyCtrlA && msg.Type <= tea.KeyCtrlZ {
		return fmt.Sprintf("KC_%c", 'A'+rune(msg.Type-tea.KeyCtrlA)), nil
	}
	if msg.Type == tea.KeyRunes && len(msg.Runes) == 1 {
		r := msg.Runes[0]
		if b, ok := usShifted[r]; ok {
			r = b
		}
		switch {
		case r >= 'a' && r <= 'z':
			return "KC_" + strings.ToUpper(string(r)), nil
		case r >= 'A' && r <= 'Z':
			return "KC_" + string(r), nil
		case r >= '0' && r <= '9':
			return "KC_" + string(r), nil
		}
		if n, ok := symbolKeys[r]; ok {
			return n, nil
		}
		return "", fmt.Errorf("cannot tell which key %q is; search for it instead", string(msg.Runes))
	}
	return "", fmt.Errorf("the terminal does not report that key (%s); search for it instead", msg.String())
}

// keyItems lists plain keycodes for a key list.
func keyItems(basicOnly bool) []item {
	var out []item
	for _, k := range keycode.Keys(basicOnly) {
		title := k.Desc
		detail := string(k.Cat)
		if k.Friendly != "" {
			detail = k.Friendly + " · " + detail
		} else {
			detail = k.Name + " · " + detail
		}
		out = append(out, item{title: title, detail: detail, value: k.Name, search: k.Friendly + " " + keycode.Label(k.Name, 10)})
	}
	return out
}
