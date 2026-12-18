package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// textStep asks for a line of text.
type textStep struct {
	title    string
	hint     string
	value    string
	err      string
	validate func(string) error
	onDone   func(string)

	// alt, if set, is offered when validation fails: altOK(err) decides
	// whether to show it, and alt(value) handles the value instead.
	altLabel string
	altOK    func(error) bool
	alt      func(string)
	lastErr  error

	multiLine bool // the value may contain newlines (macro text), shown as ⏎; elsewhere pasted newlines become spaces
}

func (s *textStep) handle(msg tea.KeyMsg) (bool, bool) {
	s.err = ""
	if msg.Type != tea.KeyTab {
		defer func() {
			if msg.Type != tea.KeyEnter {
				s.lastErr = nil
			}
		}()
	}
	switch msg.Type {
	case tea.KeyEsc, tea.KeyCtrlC:
		return false, true
	case tea.KeyEnter:
		v := s.value
		if !s.multiLine {
			v = strings.TrimSpace(v)
		}
		s.lastErr = nil
		if s.validate != nil {
			if err := s.validate(v); err != nil {
				s.err, s.lastErr = err.Error(), err
				return false, false
			}
		}
		s.onDone(v)
		return true, false
	case tea.KeyTab:
		if s.showAlt() {
			s.alt(s.value)
			return true, false
		}
	case tea.KeyBackspace:
		if r := []rune(s.value); len(r) > 0 {
			s.value = string(r[:len(r)-1])
		}
	case tea.KeyCtrlU:
		s.value = ""
	case tea.KeySpace:
		s.value += " "
	case tea.KeyRunes:
		text := string(msg.Runes)
		if msg.Paste {
			text = strings.TrimRight(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
			if !s.multiLine {
				text = strings.ReplaceAll(text, "\n", " ")
			}
		}
		s.value += text
	}
	return false, false
}

func (s *textStep) showAlt() bool {
	return s.alt != nil && s.lastErr != nil && s.altOK(s.lastErr)
}

func (s *textStep) view(z *zones) string {
	var b strings.Builder
	b.WriteString(promptStyle.Render(s.title) + "\n\n")
	shown := s.value
	if s.multiLine {
		shown = strings.ReplaceAll(shown, "\n", "⏎")
	}
	b.WriteString(promptStyle.Render("> ") + shown + "█\n\n")
	switch {
	case s.err != "":
		b.WriteString(errStyle.Render(s.err) + "\n")
	case s.hint != "":
		b.WriteString(dimStyle.Render(s.hint) + "\n")
	}
	b.WriteString(button(z, "w:ok", "enter OK") + " " + button(z, "w:back", "esc back"))
	if s.showAlt() {
		b.WriteString(" " + button(z, "btn:tab", "tab "+s.altLabel))
	}
	return boxStyle.Render(b.String())
}

// confirmStep asks yes or no. Warnings are shown in red.
type confirmStep struct {
	title    string
	lines    []string
	warnings []string
	onYes    func()
}

func (s *confirmStep) handle(msg tea.KeyMsg) (bool, bool) {
	switch strings.ToLower(msg.String()) {
	case "y":
		s.onYes()
		return true, false
	case "n", "esc", "ctrl+c", "q":
		return false, true
	}
	return false, false
}

func (s *confirmStep) view(z *zones) string {
	var b strings.Builder
	b.WriteString(promptStyle.Render(s.title) + "\n")
	for _, w := range s.warnings {
		b.WriteString("\n" + errStyle.Render("⚠ "+w))
	}
	if len(s.warnings) > 0 {
		b.WriteString("\n")
	}
	for _, l := range s.lines {
		b.WriteString("\n" + itemStyle.Render(l))
	}
	b.WriteString("\n\n" + button(z, "w:yes", "y Yes") + " " + button(z, "w:no", "n No"))
	return boxStyle.Render(b.String())
}

var buttonStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("0")).Background(lipgloss.Color("244"))

// button renders a clickable label.
func button(z *zones, id, label string) string {
	return z.mark(id, buttonStyle.Render(" "+label+" "))
}
