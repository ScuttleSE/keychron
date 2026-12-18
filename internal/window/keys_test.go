package window

import (
	"testing"

	"gioui.org/io/key"
	tea "github.com/charmbracelet/bubbletea"
)

func TestKeyMsg(t *testing.T) {
	tests := []struct {
		name key.Name
		mods key.Modifiers
		want string // tea.KeyMsg.String(), "" for no message
	}{
		{key.NameEscape, 0, "esc"},
		{key.NameReturn, 0, "enter"},
		{key.NameTab, 0, "tab"},
		{key.NameTab, key.ModShift, "shift+tab"},
		{key.NameDeleteBackward, 0, "backspace"},
		{key.NameDeleteForward, 0, "delete"},
		{key.NameUpArrow, 0, "up"},
		{key.NameDownArrow, key.ModCtrl, "ctrl+down"},
		{key.NameLeftArrow, key.ModShift, "shift+left"},
		{key.NamePageUp, 0, "pgup"},
		{key.NamePageDown, 0, "pgdown"},
		{key.NameHome, 0, "home"},
		{key.NameEnd, 0, "end"},
		{key.NameF5, 0, "f5"},
		{"R", key.ModCtrl, "ctrl+r"},
		{"S", key.ModCtrl, "ctrl+s"},
		{"R", key.ModCtrl | key.ModShift, "ctrl+r"},
		{"X", key.ModAlt, "alt+x"},
		{"X", key.ModAlt | key.ModShift, "alt+X"},
		{key.NameSpace, key.ModCtrl, "ctrl+@"},
		// Keys that make text come as an EditEvent.
		{"A", 0, ""},
		{"A", key.ModShift, ""},
		{key.NameSpace, 0, ""},
		{"1", 0, ""},
	}
	for _, tt := range tests {
		msg := keyMsg(key.Event{Name: tt.name, Modifiers: tt.mods, State: key.Press})
		got := ""
		if msg != nil {
			got = msg.(tea.KeyMsg).String()
		}
		if got != tt.want {
			t.Errorf("keyMsg(%q, %v) = %q, want %q", tt.name, tt.mods, got, tt.want)
		}
	}
}

func TestTextMsg(t *testing.T) {
	var got []string
	for _, m := range textMsg("aÅ !") {
		got = append(got, m.(tea.KeyMsg).String())
	}
	want := []string{"a", "Å", " ", "!"}
	if len(got) != len(want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("rune %d: got %q, want %q", i, got[i], want[i])
		}
	}
	if k := textMsg(" ")[0].(tea.KeyMsg); k.Type != tea.KeySpace {
		t.Errorf("space: type %v, want KeySpace", k.Type)
	}
}
