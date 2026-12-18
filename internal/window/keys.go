package window

import (
	"strings"
	"unicode/utf8"

	"gioui.org/io/key"
	tea "github.com/charmbracelet/bubbletea"
)

var namedKeys = map[key.Name]tea.KeyType{
	key.NameEscape:         tea.KeyEsc,
	key.NameReturn:         tea.KeyEnter,
	key.NameEnter:          tea.KeyEnter,
	key.NameTab:            tea.KeyTab,
	key.NameDeleteBackward: tea.KeyBackspace,
	key.NameDeleteForward:  tea.KeyDelete,
	key.NameUpArrow:        tea.KeyUp,
	key.NameDownArrow:      tea.KeyDown,
	key.NameLeftArrow:      tea.KeyLeft,
	key.NameRightArrow:     tea.KeyRight,
	key.NameHome:           tea.KeyHome,
	key.NameEnd:            tea.KeyEnd,
	key.NamePageUp:         tea.KeyPgUp,
	key.NamePageDown:       tea.KeyPgDown,
	key.NameF1:             tea.KeyF1,
	key.NameF2:             tea.KeyF2,
	key.NameF3:             tea.KeyF3,
	key.NameF4:             tea.KeyF4,
	key.NameF5:             tea.KeyF5,
	key.NameF6:             tea.KeyF6,
	key.NameF7:             tea.KeyF7,
	key.NameF8:             tea.KeyF8,
	key.NameF9:             tea.KeyF9,
	key.NameF10:            tea.KeyF10,
	key.NameF11:            tea.KeyF11,
	key.NameF12:            tea.KeyF12,
}

// The keys with Shift or Ctrl that a terminal sends as their own key types.
var (
	shiftKeys = map[tea.KeyType]tea.KeyType{
		tea.KeyTab: tea.KeyShiftTab, tea.KeyUp: tea.KeyShiftUp, tea.KeyDown: tea.KeyShiftDown,
		tea.KeyLeft: tea.KeyShiftLeft, tea.KeyRight: tea.KeyShiftRight,
		tea.KeyHome: tea.KeyShiftHome, tea.KeyEnd: tea.KeyShiftEnd,
	}
	ctrlKeys = map[tea.KeyType]tea.KeyType{
		tea.KeyUp: tea.KeyCtrlUp, tea.KeyDown: tea.KeyCtrlDown, tea.KeyLeft: tea.KeyCtrlLeft,
		tea.KeyRight: tea.KeyCtrlRight, tea.KeyHome: tea.KeyCtrlHome, tea.KeyEnd: tea.KeyCtrlEnd,
		tea.KeyPgUp: tea.KeyCtrlPgUp, tea.KeyPgDown: tea.KeyCtrlPgDown,
	}
)

// keyMsg converts a key press into the message that bubbletea makes from
// the bytes of a terminal. It returns nil for keys that make text: the
// text comes as a key.EditEvent (see textMsg).
func keyMsg(e key.Event) tea.Msg {
	mods := e.Modifiers
	ctrl, alt, shift := mods.Contain(key.ModCtrl), mods.Contain(key.ModAlt), mods.Contain(key.ModShift)
	if t, ok := namedKeys[e.Name]; ok {
		switch {
		case ctrl && ctrlKeys[t] != 0:
			t = ctrlKeys[t]
		case shift && shiftKeys[t] != 0:
			t = shiftKeys[t]
		}
		return tea.KeyMsg{Type: t, Alt: alt}
	}
	if e.Name == key.NameSpace {
		if ctrl {
			return tea.KeyMsg{Type: tea.KeyCtrlAt}
		}
		if alt {
			return tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}, Alt: true}
		}
		return nil
	}
	n := string(e.Name)
	if utf8.RuneCountInString(n) != 1 {
		return nil
	}
	r, _ := utf8.DecodeRuneInString(n)
	switch {
	case ctrl && r >= 'A' && r <= 'Z':
		return tea.KeyMsg{Type: tea.KeyCtrlA + tea.KeyType(r-'A'), Alt: alt}
	case alt && !ctrl:
		if !shift {
			n = strings.ToLower(n)
		}
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(n), Alt: true}
	}
	return nil
}

// textMsg converts typed text into key messages, one for each rune, as
// bubbletea does for the bytes of a terminal.
func textMsg(text string) []tea.Msg {
	var msgs []tea.Msg
	for _, r := range text {
		if r == ' ' {
			msgs = append(msgs, tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}})
			continue
		}
		msgs = append(msgs, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	return msgs
}
