package config

import (
	"fmt"

	"github.com/ScuttleSE/keychron/internal/keycode"
	"github.com/ScuttleSE/keychron/internal/macro"
)

// CheckMacroName reports whether name can be used for macro self (-1 for
// a new macro).
func (c *Config) CheckMacroName(name string, self int) error {
	if !layerName.MatchString(name) {
		return fmt.Errorf("use letters, digits and _, starting with a letter")
	}
	for i, m := range c.Macros {
		if i != self && m.Name == name {
			return fmt.Errorf("a macro named %q already exists", name)
		}
	}
	return nil
}

// MacroSlots returns the number of macros the keyboard holds.
func (c *Config) MacroSlots() int {
	lay, err := c.Layout()
	if err != nil {
		return 0
	}
	return lay.MacroCount
}

// MacroBytes returns the encoded size of steps for this config's host layout.
func (c *Config) MacroBytes(steps []macro.Step) (int, error) {
	b, err := macro.Encode(steps, c.MacroOptions(), c.Context())
	return len(b) + 1, err // + the terminating NUL
}

// AddMacro appends a macro and returns its index.
func (c *Config) AddMacro(name string, steps []macro.Step) (int, error) {
	if err := c.CheckMacroName(name, -1); err != nil {
		return 0, err
	}
	if len(c.Macros) >= c.MacroSlots() {
		return 0, fmt.Errorf("the keyboard has %d macro slots, all used", c.MacroSlots())
	}
	c.Macros = append(c.Macros, Macro{Name: name, Steps: steps})
	return len(c.Macros) - 1, nil
}

// SetMacro replaces the name and steps of macro i. Keys refer to macros by
// number, so renaming needs no other changes.
func (c *Config) SetMacro(i int, name string, steps []macro.Step) error {
	if i < 0 || i >= len(c.Macros) {
		return fmt.Errorf("macro %d out of range", i)
	}
	if err := c.CheckMacroName(name, i); err != nil {
		return err
	}
	c.Macros[i] = Macro{Name: name, Steps: steps}
	return nil
}

// MacroRefs lists the keys that run macro i.
func (c *Config) MacroRefs(i int) []LayerRef {
	ctx := c.Context()
	var out []LayerRef
	c.visit(func(where string, kc *string) {
		if a, err := keycode.AnalyzeExpr(*kc, ctx); err == nil && a.Kind == keycode.KindMacro && a.N == i {
			out = append(out, LayerRef{Where: where, Expr: *kc})
		}
	})
	return out
}

// DeleteMacro removes macro i. Keys that ran it are disabled; keys that run
// later macros are renumbered.
func (c *Config) DeleteMacro(i int) error {
	if i < 0 || i >= len(c.Macros) {
		return fmt.Errorf("macro %d out of range", i)
	}
	ctx := c.Context()
	ctx.Macros, ctx.TapDances = 32, 256
	type fix struct {
		kc *string
		n  int
	}
	var fixes []fix
	c.visit(func(_ string, kc *string) {
		a, err := keycode.AnalyzeExpr(*kc, ctx)
		if err != nil || a.Kind != keycode.KindMacro || a.N < i {
			return
		}
		fixes = append(fixes, fix{kc, a.N})
	})
	c.Macros = append(c.Macros[:i:i], c.Macros[i+1:]...)
	nctx := c.Context()
	nctx.Macros, nctx.TapDances = 32, 256
	for _, f := range fixes {
		if f.n == i {
			*f.kc = "KC_NO"
		} else {
			*f.kc = keycode.Action{Kind: keycode.KindMacro, N: f.n - 1}.Expr(nctx)
		}
	}
	return nil
}
