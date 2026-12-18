package tui

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ScuttleSE/keychron/internal/config"
	"github.com/ScuttleSE/keychron/internal/keycode"
	"github.com/ScuttleSE/keychron/internal/macro"
)

// macroEditor edits the steps of one macro. Adding a step opens a dialog
// on top of it; the dialog adds the step and closes again.
type macroEditor struct {
	m        *Model
	w        *wizard
	name     string
	steps    []macro.Step
	cursor   int
	err      string
	existing bool // editing a saved macro: offer delete
	idx      int  // index of the saved macro, when existing
	onDone   func(steps []macro.Step)
	onDelete func()
}

func stepText(s macro.Step) string { return macro.Describe([]macro.Step{s}) }

func (e *macroEditor) add(s macro.Step) {
	at := min(e.cursor+1, len(e.steps))
	if len(e.steps) == 0 {
		at = 0
	}
	e.steps = append(e.steps[:at:at], append([]macro.Step{s}, e.steps[at:]...)...)
	e.cursor = at
}

// closeWith returns a callback that adds s and returns to the editor.
func (e *macroEditor) closeWith(s macro.Step) {
	e.add(s)
	// Pop every dialog above the editor.
	for len(e.w.steps) > 0 && e.w.top() != step(e) {
		e.w.steps = e.w.steps[:len(e.w.steps)-1]
	}
}

func (e *macroEditor) handle(msg tea.KeyMsg) (bool, bool) {
	e.err = ""
	ctx := e.m.ctx()
	switch msg.String() {
	case "esc", "ctrl+c":
		return false, true
	case "enter":
		if len(e.steps) == 0 {
			e.err = "add at least one step"
			return false, false
		}
		if _, err := macro.Encode(e.steps, e.m.cfg.MacroOptions(), ctx); err != nil {
			e.err = err.Error()
			return false, false
		}
		e.onDone(e.steps)
		return true, false
	case "up", "k":
		e.cursor = max(0, e.cursor-1)
	case "down", "j":
		e.cursor = min(len(e.steps)-1, e.cursor+1)
	case "d", "delete", "backspace":
		if len(e.steps) > 0 {
			e.steps = append(e.steps[:e.cursor], e.steps[e.cursor+1:]...)
			e.cursor = max(0, min(e.cursor, len(e.steps)-1))
		}
	case "K":
		if e.cursor > 0 {
			e.steps[e.cursor-1], e.steps[e.cursor] = e.steps[e.cursor], e.steps[e.cursor-1]
			e.cursor--
		}
	case "J":
		if e.cursor < len(e.steps)-1 {
			e.steps[e.cursor+1], e.steps[e.cursor] = e.steps[e.cursor], e.steps[e.cursor+1]
			e.cursor++
		}
	case "t":
		e.w.push(&textStep{
			title:     "macro " + e.name + " · text to type",
			hint:      "typed with host layout " + e.m.cfg.Host() + unicodeNote(e.m.cfg) + " · paste with ctrl+v (window) or your terminal's paste; line breaks (⏎) are typed as Enter",
			multiLine: true,
			validate: func(v string) error {
				if v == "" {
					return fmt.Errorf("type some text")
				}
				_, err := macro.Encode([]macro.Step{{Text: v}}, e.m.cfg.MacroOptions(), ctx)
				return err
			},
			onDone:   func(v string) { e.closeWith(macro.Step{Text: v}) },
			altLabel: "Turn on Unicode input (Ctrl+Shift+U) and add",
			altOK: func(err error) bool {
				var ue *macro.UntypeableError
				return e.m.cfg.Unicode == "" && errors.As(err, &ue)
			},
			alt: func(v string) {
				_ = e.m.cfgOp(func(c *config.Config) error {
					c.Unicode = "ctrl_shift_u"
					return nil
				})
				e.closeWith(macro.Step{Text: v})
			},
		})
	case "a":
		l := newList("macro "+e.name+" · key to press", keyItems(true), "")
		l.capture = captureKey
		e.w.push(&listStep{list: l, onDone: func(v string) { e.closeWith(macro.Step{Tap: v}) }})
	case "s":
		e.w.push(&modsStep{modsPicker: newModsPicker("macro "+e.name+" · shortcut: modifiers", 0), onDone: func(mods uint16) {
			l := newList("macro "+e.name+" · shortcut: key", keyItems(true), "")
			l.capture = captureKey
			e.w.push(&listStep{list: l, onDone: func(v string) {
				code, _ := keycode.Encode(v, ctx)
				e.closeWith(macro.Step{Tap: keycode.Action{Kind: keycode.KindShortcut, Mods: mods, Key: code}.Expr(ctx)})
			}})
		}})
	case "w":
		e.w.push(&textStep{
			title: "macro " + e.name + " · pause in milliseconds",
			value: "100",
			validate: func(v string) error {
				if n, err := strconv.Atoi(v); err != nil || n <= 0 || n > 60000 {
					return fmt.Errorf("a number of milliseconds, 1 to 60000")
				}
				return nil
			},
			onDone: func(v string) {
				n, _ := strconv.Atoi(v)
				e.closeWith(macro.Step{Wait: n})
			},
		})
	case "U":
		_ = e.m.cfgOp(func(c *config.Config) error {
			if c.Unicode == "" {
				c.Unicode = "ctrl_shift_u"
			} else {
				c.Unicode = ""
			}
			return nil
		})
	case "X":
		if e.existing {
			e.onDelete()
			return true, false
		}
	}
	return false, false
}

// click selects step i.
func (e *macroEditor) click(i int) {
	if i >= 0 && i < len(e.steps) {
		e.cursor = i
	}
}

func (e *macroEditor) view(z *zones) string {
	var b strings.Builder
	b.WriteString(promptStyle.Render("macro "+e.name+" · steps") + "\n\n")
	if len(e.steps) == 0 {
		b.WriteString(dimStyle.Render("no steps yet: add text, a key, a shortcut or a pause") + "\n")
	}
	for i, s := range e.steps {
		line := fmt.Sprintf("%2d. %s", i+1, stepText(s))
		if i == e.cursor {
			line = selStyle.Render(line)
		} else {
			line = itemStyle.Render(line)
		}
		b.WriteString(z.mark(fmt.Sprintf("item:%d", i), line) + "\n")
	}
	b.WriteString("\n")
	used := 0
	for i, mc := range e.m.cfg.Macros {
		if !(e.existing && i == e.idx) {
			n, _ := e.m.cfg.MacroBytes(mc.Steps)
			used += n
		}
	}
	mine, err := e.m.cfg.MacroBytes(e.steps)
	switch {
	case e.err != "":
		b.WriteString(errStyle.Render(e.err) + "\n")
	case err != nil:
		b.WriteString(errStyle.Render(err.Error()) + "\n")
	default:
		info := fmt.Sprintf("this macro: %d bytes · all macros: %d of %d bytes", mine, used+mine, e.m.cfg.MacroCapacity())
		st := dimStyle
		if used+mine > e.m.cfg.MacroCapacity() {
			st = errStyle
		}
		b.WriteString(st.Render(info) + "\n")
	}
	buttons := [][2]string{{"t", "t Add text"}, {"a", "a Add key"}, {"s", "s Add shortcut"}, {"w", "w Add pause"}, {"d", "d Delete step"}, {"K", "K Up"}, {"J", "J Down"}}
	for i, bt := range buttons {
		if i > 0 {
			b.WriteString(" ")
		}
		b.WriteString(button(z, "btn:"+bt[0], bt[1]))
	}
	uni := "U Unicode input: off"
	if e.m.cfg.Unicode != "" {
		uni = "U Unicode input: Ctrl+Shift+U"
	}
	b.WriteString("\n" + button(z, "w:ok", "enter Done") + " " + button(z, "w:back", "esc Cancel") + " " + button(z, "btn:U", uni))
	if e.existing {
		b.WriteString(" " + button(z, "btn:X", "X Delete macro"))
	}
	return boxStyle.Render(b.String())
}

// macroStep starts the "Run a macro" part of the key editor.
func (m *Model) macroStep(w *wizard, where string, current int, finish func(keycode.Action)) step {
	items := []item{{title: "+ New macro…", detail: "make a macro and put it on this key", value: "new"}}
	if len(m.cfg.Macros) > 0 {
		items = append(items, item{title: "✎ Edit a macro…", detail: "change or delete a macro", value: "edit"})
	}
	for i, mc := range m.cfg.Macros {
		items = append(items, item{title: mc.Name, detail: macro.Describe(mc.Steps), value: strconv.Itoa(i)})
	}
	cur := "new"
	if current >= 0 && current < len(m.cfg.Macros) {
		cur = strconv.Itoa(current)
	}
	l := newList(where+" · macro", items, cur)
	l.hint = fmt.Sprintf("%d of %d macro slots used", len(m.cfg.Macros), m.cfg.MacroSlots())
	var ls *listStep
	ls = &listStep{list: l, onDone: func(v string) {
		switch v {
		case "new":
			if len(m.cfg.Macros) >= m.cfg.MacroSlots() {
				l.err = fmt.Sprintf("all %d macro slots are used", m.cfg.MacroSlots())
				return
			}
			w.push(&textStep{
				title:    "new macro · name",
				validate: func(v string) error { return m.cfg.CheckMacroName(v, -1) },
				onDone: func(name string) {
					w.push(&macroEditor{m: m, w: w, name: name, onDone: func(steps []macro.Step) {
						var n int
						err := m.cfgOp(func(c *config.Config) error {
							var err error
							n, err = c.AddMacro(name, steps)
							return err
						})
						if err != nil {
							m.status = err.Error()
							return
						}
						m.status = "macro " + name + " added · save, then push to send it to the keyboard"
						finish(keycode.Action{Kind: keycode.KindMacro, N: n})
					}})
				},
			})
		case "edit":
			var its []item
			for i, mc := range m.cfg.Macros {
				its = append(its, item{title: mc.Name, detail: macro.Describe(mc.Steps), value: strconv.Itoa(i)})
			}
			pick := newList("edit which macro?", its, cur)
			w.push(&listStep{list: pick, onDone: func(v string) {
				i, _ := strconv.Atoi(v)
				mc := m.cfg.Macros[i]
				w.push(&textStep{
					title:    "macro " + mc.Name + " · name",
					value:    mc.Name,
					validate: func(v string) error { return m.cfg.CheckMacroName(v, i) },
					onDone: func(name string) {
						w.push(&macroEditor{
							m: m, w: w, name: name, existing: true, idx: i,
							steps: append([]macro.Step(nil), mc.Steps...),
							onDone: func(steps []macro.Step) {
								if err := m.cfgOp(func(c *config.Config) error { return c.SetMacro(i, name, steps) }); err != nil {
									m.status = err.Error()
								} else {
									m.status = "macro " + name + " saved · push to send it to the keyboard"
								}
								w.finish(m.current(m.target))
							},
							onDelete: func() {
								refs := len(m.cfg.MacroRefs(i))
								if err := m.cfgOp(func(c *config.Config) error { return c.DeleteMacro(i) }); err != nil {
									m.status = err.Error()
								} else {
									m.status = fmt.Sprintf("macro %s deleted; %d key(s) that ran it are disabled", mc.Name, refs)
								}
								w.finish(m.current(m.target))
							},
						})
					},
				})
			}})
		default:
			n, _ := strconv.Atoi(v)
			finish(keycode.Action{Kind: keycode.KindMacro, N: n})
		}
	}}
	return ls
}

func unicodeNote(c *config.Config) string {
	if c.Unicode != "" {
		return " (other characters via Ctrl+Shift+U)"
	}
	return ""
}
