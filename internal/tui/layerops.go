package tui

import (
	"fmt"
	"strings"

	"github.com/ScuttleSE/keychron/internal/config"
)

// switchNames describes which layers the Mac/Win switch selects.
func switchNames(c *config.Config) string {
	name := func(i int) string {
		if i < len(c.Layers) {
			return c.Layers[i].Name
		}
		return "nothing (no layer " + fmt.Sprint(i) + ")"
	}
	return fmt.Sprintf("switch: Mac → %s, Win → %s", name(0), name(2))
}

// cfgOp applies op to the config with undo.
func (m *Model) cfgOp(op func(c *config.Config) error) error {
	before := m.cfg.Clone()
	if err := op(m.cfg); err != nil {
		m.cfg = before
		return err
	}
	if len(m.undo) < m.savedLen {
		m.savedLen = -1
	}
	m.undo = append(m.undo, edit{layer: m.layer, key: m.sel, snapshot: before})
	m.dirty = len(m.undo) != m.savedLen
	return nil
}

// layerOp applies op to the config with undo, and sets a status message.
func (m *Model) layerOp(op func(c *config.Config) error, layer int, countChanged bool) error {
	before := m.cfg.Clone()
	if err := op(m.cfg); err != nil {
		return err
	}
	if len(m.undo) < m.savedLen {
		m.savedLen = -1
	}
	m.undo = append(m.undo, edit{layer: m.layer, key: m.sel, snapshot: before})
	m.dirty = len(m.undo) != m.savedLen
	m.layer = max(0, min(layer, len(m.cfg.Layers)-1))
	var notes []string
	if countChanged {
		notes = append(notes, fmt.Sprintf("%d layers: flash to apply (push cannot change the layer count)", len(m.cfg.Layers)))
	}
	if sw := switchNames(m.cfg); sw != switchNames(before) {
		notes = append(notes, sw)
	}
	if len(m.cfg.Macros) > 0 {
		if buf, err := m.cfg.MacroBuffer(); err == nil && len(buf) > m.cfg.MacroCapacity() {
			notes = append(notes, fmt.Sprintf("macros no longer fit: %d of %d bytes", len(buf), m.cfg.MacroCapacity()))
		}
	}
	m.status = strings.Join(notes, " · ")
	return nil
}

func (m *Model) moveLayer(dir int) {
	to := m.layer + dir
	if to < 0 || to >= len(m.cfg.Layers) {
		return
	}
	from := m.layer
	if err := m.layerOp(func(c *config.Config) error { return c.MoveLayer(from, to) }, to, false); err != nil {
		m.status = err.Error()
	}
}

func (m *Model) newAddLayerWizard() *wizard {
	w := &wizard{}
	cur := m.cfg.Layers[m.layer].Name
	at := m.layer + 1
	title := fmt.Sprintf("new layer after %s · name", cur)
	hint := ""
	if len(m.cfg.Layers) >= config.MaxLayers {
		hint = fmt.Sprintf("at most %d layers", config.MaxLayers)
	} else {
		lay, _ := m.cfg.Layout()
		per := lay.Matrix[0]*lay.Matrix[1]*2 + lay.Encoders*4
		hint = fmt.Sprintf("each layer uses %d bytes of macro space (%d left now)", per, m.cfg.MacroCapacity())
	}
	w.push(&textStep{
		title:    title,
		hint:     hint,
		validate: func(v string) error { return m.cfg.CheckLayerName(v, -1) },
		onDone: func(name string) {
			kinds := newList("new layer "+name+" · start with", []item{
				{title: "Empty", detail: "every key: same as the layer below", value: "empty"},
				{title: "Copy of " + cur, detail: "same keys, knob and lighting", value: "copy"},
			}, "empty")
			w.push(&listStep{list: kinds, onDone: func(kind string) {
				var l config.Layer
				var err error
				if kind == "copy" {
					l = m.cfg.CopyLayer(m.layer, name)
				} else {
					l, err = m.cfg.EmptyLayer(name)
				}
				if err == nil {
					err = m.layerOp(func(c *config.Config) error { return c.InsertLayer(at, l) }, at, true)
				}
				if err != nil {
					kinds.err = err.Error()
					return
				}
				w.finish("")
			}})
		},
	})
	return w
}

func (m *Model) newRenameWizard() *wizard {
	w := &wizard{}
	i := m.layer
	w.push(&textStep{
		title:    "rename layer " + m.cfg.Layers[i].Name,
		value:    m.cfg.Layers[i].Name,
		hint:     "keys that refer to it are updated",
		validate: func(v string) error { return m.cfg.CheckLayerName(v, i) },
		onDone: func(name string) {
			if err := m.layerOp(func(c *config.Config) error { return c.RenameLayer(i, name) }, i, false); err != nil {
				m.status = err.Error()
			}
			w.finish("")
		},
	})
	return w
}

func (m *Model) newDeleteWizard() *wizard {
	w := &wizard{}
	i := m.layer
	name := m.cfg.Layers[i].Name
	var warnings, lines []string
	if len(m.cfg.Layers) == 1 {
		warnings = append(warnings, "this is the only layer and cannot be deleted")
	}
	// What the switch selects after the delete.
	after := m.cfg.Clone()
	if after.DeleteLayer(i) == nil {
		for _, sw := range config.SwitchLayers {
			pos := map[int]string{0: "Mac", 2: "Win"}[sw]
			switch {
			case sw >= len(after.Layers):
				warnings = append(warnings, fmt.Sprintf("the %s switch position selects layer %d, which will not exist: the keyboard will not type in that position", pos, sw))
			case sw < len(m.cfg.Layers) && after.Layers[sw].Name != m.cfg.Layers[sw].Name:
				warnings = append(warnings, fmt.Sprintf("the %s switch position will select %s instead of %s", pos, after.Layers[sw].Name, m.cfg.Layers[sw].Name))
			}
		}
	}
	refs := m.cfg.LayerRefs(i)
	if len(refs) > 0 {
		lines = append(lines, fmt.Sprintf("%d key(s) refer to %s and will be disabled:", len(refs), name))
		for j, r := range refs {
			if j == 8 {
				lines = append(lines, fmt.Sprintf("  … and %d more", len(refs)-8))
				break
			}
			lines = append(lines, "  "+r.Where+": "+m.describe(r.Expr))
		}
	}
	lines = append(lines, "Layers after it move down one place. Flash to apply. u undoes this.")
	w.push(&confirmStep{
		title:    "Delete layer " + name + "?",
		warnings: warnings,
		lines:    lines,
		onYes: func() {
			if err := m.layerOp(func(c *config.Config) error { return c.DeleteLayer(i) }, i, true); err != nil {
				m.status = err.Error()
			}
			w.finish("")
		},
	})
	return w
}
