package tui

import (
	"fmt"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const listRows = 10

var (
	boxStyle    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("214")).Padding(0, 1)
	selStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("0")).Background(lipgloss.Color("214"))
	itemStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("252"))
	dimStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	errStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	promptStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Bold(true)
)

// item is one choice in a list.
type item struct {
	title  string // main text
	detail string // secondary text
	value  string // returned on selection
	search string // extra search text
}

// list is a searchable single-choice list. With freeText, the typed query
// itself can be returned (checked by validate). With capture, ctrl+r waits
// for a key press and selects the matching item.
type list struct {
	title     string
	hint      string
	all       []item
	items     []item
	query     string
	cursor    int
	scroll    int
	err       string
	freeText  bool
	validate  func(string) error
	capture   func(tea.KeyMsg) (string, error) // returns an item value
	capturing bool
}

func newList(title string, items []item, current string) *list {
	l := &list{title: title, all: items}
	l.filter()
	for i, it := range l.items {
		if it.value == current {
			l.cursor = i
			l.scroll = max(0, i-listRows/2)
			break
		}
	}
	return l
}

func rankItem(it item, q string) int {
	if q == "" {
		return 0
	}
	q = strings.ToLower(q)
	fields := []string{strings.ToLower(it.title), strings.ToLower(it.value), strings.ToLower(strings.TrimPrefix(it.value, "KC_"))}
	for _, w := range strings.Fields(strings.ToLower(it.search)) {
		fields = append(fields, w)
	}
	best := -1
	for _, f := range fields {
		r := -1
		switch {
		case f == q:
			r = 0
		case strings.HasPrefix(f, q):
			r = 1
		case strings.Contains(f, q):
			r = 3
		}
		if r >= 0 && (best < 0 || r < best) {
			best = r
		}
	}
	if best < 0 && strings.Contains(strings.ToLower(it.detail), q) {
		best = 4
	}
	return best
}

func (l *list) filter() {
	type scored struct {
		it item
		r  int
		i  int
	}
	var out []scored
	for i, it := range l.all {
		if r := rankItem(it, l.query); r >= 0 {
			out = append(out, scored{it, r, i})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].r < out[j].r })
	l.items = l.items[:0]
	for _, s := range out {
		l.items = append(l.items, s.it)
	}
	l.cursor, l.scroll = 0, 0
}

func (l *list) choice() string {
	if l.freeText && (strings.Contains(l.query, "(") || strings.HasPrefix(l.query, "#") || len(l.items) == 0) {
		return strings.TrimSpace(l.query)
	}
	if len(l.items) == 0 {
		return ""
	}
	return l.items[l.cursor].value
}

// hasEmpty reports whether an item has an empty value (a valid choice).
func (l *list) hasEmpty() bool {
	return len(l.items) > 0 && l.items[l.cursor].value == ""
}

func (l *list) selectValue(v string) bool {
	l.query = ""
	l.filter()
	for i, it := range l.items {
		if it.value == v {
			l.cursor = i
			l.scroll = max(0, i-listRows/2)
			return true
		}
	}
	return false
}

// click selects item i; clicking the selected item chooses it.
func (l *list) click(i int) (chooseNow bool) {
	if i < 0 || i >= len(l.items) {
		return false
	}
	if l.cursor == i {
		return true
	}
	l.cursor = i
	return false
}

// update handles a key; it returns the chosen value when done.
func (l *list) update(msg tea.KeyMsg) (value string, done, cancelled bool) {
	if l.capturing {
		l.capturing = false
		v, err := l.capture(msg)
		if err != nil {
			l.err = err.Error()
		} else if !l.selectValue(v) {
			l.err = "that key is not in this list"
		} else {
			l.err = ""
		}
		return "", false, false
	}
	l.err = ""
	switch msg.Type {
	case tea.KeyEsc, tea.KeyCtrlC:
		return "", false, true
	case tea.KeyEnter:
		v := l.choice()
		if v == "" && !l.hasEmpty() {
			l.err = "nothing selected"
			return "", false, false
		}
		if l.validate != nil && v != "" {
			if err := l.validate(v); err != nil {
				l.err = err.Error()
				return "", false, false
			}
		}
		return v, true, false
	case tea.KeyCtrlR:
		if l.capture != nil {
			l.capturing = true
		}
	case tea.KeyTab:
		if l.freeText && len(l.items) > 0 {
			l.query = l.items[l.cursor].value
			l.filter()
		}
	case tea.KeyUp, tea.KeyCtrlP:
		if l.cursor > 0 {
			l.cursor--
		}
	case tea.KeyDown, tea.KeyCtrlN:
		if l.cursor < len(l.items)-1 {
			l.cursor++
		}
	case tea.KeyPgUp:
		l.cursor = max(0, l.cursor-listRows)
	case tea.KeyPgDown:
		l.cursor = max(0, min(len(l.items)-1, l.cursor+listRows))
	case tea.KeyBackspace:
		if r := []rune(l.query); len(r) > 0 {
			l.query = string(r[:len(r)-1])
			l.filter()
		}
	case tea.KeyCtrlU:
		l.query = ""
		l.filter()
	case tea.KeySpace:
		l.query += " "
		l.filter()
	case tea.KeyRunes:
		l.query += string(msg.Runes)
		l.filter()
	}
	if l.cursor < l.scroll {
		l.scroll = l.cursor
	} else if l.cursor >= l.scroll+listRows {
		l.scroll = l.cursor - listRows + 1
	}
	return "", false, false
}

func (l *list) view(z *zones) string {
	var b strings.Builder
	b.WriteString(promptStyle.Render(l.title) + "\n")
	if l.capturing {
		b.WriteString(promptStyle.Render("Press the key you want…") + "\n")
	} else {
		b.WriteString(promptStyle.Render("search: ") + l.query + "█\n")
	}
	tw := 0
	for _, it := range l.items {
		tw = max(tw, len([]rune(it.title)))
	}
	tw = min(tw, 34)
	for i := l.scroll; i < min(len(l.items), l.scroll+listRows); i++ {
		it := l.items[i]
		title := it.title
		if r := []rune(title); len(r) > tw {
			title = string(r[:tw-1]) + "…"
		}
		line := fmt.Sprintf("%-*s", tw, title)
		if i == l.cursor {
			line = selStyle.Render(line)
		} else {
			line = itemStyle.Render(line)
		}
		b.WriteString(z.mark(fmt.Sprintf("item:%d", i), line+"  "+dimStyle.Render(it.detail)) + "\n")
	}
	for i := max(0, len(l.items)-l.scroll); i < listRows; i++ {
		b.WriteString("\n")
	}
	switch {
	case l.err != "":
		b.WriteString(errStyle.Render(l.err))
	default:
		h := fmt.Sprintf("%d matches · type to search · click or enter to choose · ", len(l.items))
		if l.hint != "" {
			b.WriteString(dimStyle.Render(l.hint) + "\n")
		}
		b.WriteString(dimStyle.Render(h) + button(z, "w:back", "esc back"))
		if l.capture != nil {
			b.WriteString(" " + button(z, "w:capture", "ctrl+r press a key"))
		}
	}
	return boxStyle.Render(b.String())
}
