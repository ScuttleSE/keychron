// Package config loads, validates and writes keyboard.yaml.
package config

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/ScuttleSE/keychron/internal/color"
	"github.com/ScuttleSE/keychron/internal/keycode"
	"github.com/ScuttleSE/keychron/internal/layout"
	"github.com/ScuttleSE/keychron/internal/macro"
)

//go:embed default.yaml
var defaultYAML []byte

// Config is the source of truth for a keyboard's configuration. Keycodes
// are held as QMK expressions; files may use the readable syntax described
// in keycode/friendly.go.
type Config struct {
	Keyboard   string  `yaml:"keyboard"`
	Syntax     string  `yaml:"syntax,omitempty"`        // "readable" (default) or "qmk": how keys are written
	HostLayout string  `yaml:"host_layout,omitempty"`   // OS keyboard layout used to type macro text: us (default), se
	Unicode    string  `yaml:"unicode_input,omitempty"` // "ctrl_shift_u": type other characters with Linux Unicode input
	Layers     []Layer `yaml:"layers"`
	Macros     []Macro `yaml:"macros,omitempty"`
	TapDances  []TapDance
	RGB        *RGB `yaml:"rgb,omitempty"`
}

// RGB holds keyboard-wide lighting settings.
type RGB struct {
	CapsLock string `yaml:"caps_lock,omitempty"` // colour of the Caps Lock indicator
}

// LayerRGB lights keys while a layer is active.
type LayerRGB struct {
	Color  string `yaml:"color"`
	Keys   string `yaml:"keys,omitempty"`   // mapped (default): keys that do something on the layer; all
	Others string `yaml:"others,omitempty"` // keep (default): leave other keys to the effect; off
}

// TapDance gives one key different actions for tap, hold, double tap and
// tap-then-hold. It is built into the firmware. Empty actions fall back
// to the tap action.
type TapDance struct {
	Name      string
	Tap       string
	Hold      string
	DoubleTap string
	TapHold   string
}

// tapDanceFields lists the YAML field names with getters and setters.
var tapDanceFields = []struct {
	name string
	get  func(*TapDance) *string
}{
	{"tap", func(t *TapDance) *string { return &t.Tap }},
	{"hold", func(t *TapDance) *string { return &t.Hold }},
	{"double_tap", func(t *TapDance) *string { return &t.DoubleTap }},
	{"tap_hold", func(t *TapDance) *string { return &t.TapHold }},
}

// Macro is a named sequence of key presses, run by a {macro: name} key.
type Macro struct {
	Name  string
	Steps []macro.Step
}

type rawConfig struct {
	Keyboard   string     `yaml:"keyboard"`
	Syntax     string     `yaml:"syntax"`
	HostLayout string     `yaml:"host_layout"`
	Unicode    string     `yaml:"unicode_input"`
	Layers     []rawLayer `yaml:"layers"`
	Macros     []struct {
		Name  string      `yaml:"name"`
		Steps []yaml.Node `yaml:"steps"`
	} `yaml:"macros"`
	TapDances []struct {
		Name      string    `yaml:"name"`
		Tap       yaml.Node `yaml:"tap"`
		Hold      yaml.Node `yaml:"hold"`
		DoubleTap yaml.Node `yaml:"double_tap"`
		TapHold   yaml.Node `yaml:"tap_hold"`
	} `yaml:"tap_dances"`
	RGB *RGB `yaml:"rgb"`
}

type rawLayer struct {
	Name    string        `yaml:"name"`
	Keys    [][]yaml.Node `yaml:"keys"`
	Encoder []struct {
		CCW yaml.Node `yaml:"ccw"`
		CW  yaml.Node `yaml:"cw"`
	} `yaml:"encoder"`
	RGB *LayerRGB `yaml:"rgb"`
}

// Layer is one keymap layer. Keys holds one slice per row of the layout
// macro; Encoder holds one entry per encoder.
type Layer struct {
	Name    string     `yaml:"name"`
	Keys    [][]string `yaml:"keys"`
	Encoder []Encoder  `yaml:"encoder,omitempty"`
	RGB     *LayerRGB  `yaml:"rgb,omitempty"`
}

// Encoder maps knob rotation to keycodes.
type Encoder struct {
	CCW string `yaml:"ccw"`
	CW  string `yaml:"cw"`
}

// Flat returns the layer's keycodes in layout-macro order, matching
// layout.Layout.Keys index for index.
func (l Layer) Flat() []string {
	var out []string
	for _, row := range l.Keys {
		out = append(out, row...)
	}
	return out
}

// Set changes the keycode at layout index i and returns the previous one.
func (l Layer) Set(i int, kc string) string {
	for _, row := range l.Keys {
		if i < len(row) {
			old := row[i]
			row[i] = kc
			return old
		}
		i -= len(row)
	}
	panic(fmt.Sprintf("key index %d out of range", i))
}

// IsTransparent reports whether kc falls through to lower layers.
func IsTransparent(kc string) bool {
	return kc == "_______" || kc == "KC_TRNS" || kc == "KC_TRANSPARENT"
}

// Resolve returns the keycode that is effective for key index i when layer
// is active, following transparent keys down the layer stack, and the layer
// it comes from. Layers below the base layer of the same group are not
// consulted: it stops at layer base.
func (c *Config) Resolve(layer, base, i int) (string, int) {
	for l := layer; l >= base; l-- {
		flat := c.Layers[l].Flat()
		if i < len(flat) && !IsTransparent(flat[i]) {
			return flat[i], l
		}
	}
	return "KC_NO", base
}

// Default returns Keychron's default configuration for the Q3 ISO knob.
func Default() *Config {
	c, err := Parse(defaultYAML)
	if err != nil {
		panic(err)
	}
	return c
}

// Load reads and parses a config file.
func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(b)
}

// Parse decodes YAML into a Config, converting readable keys to QMK
// expressions. Unknown plain strings are kept so that Validate can report
// them with their position.
func Parse(b []byte) (*Config, error) {
	var raw rawConfig
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(&raw); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if raw.Syntax != "" && raw.Syntax != "readable" && raw.Syntax != "qmk" {
		return nil, fmt.Errorf("parse config: syntax must be readable or qmk, not %q", raw.Syntax)
	}
	c := &Config{Keyboard: raw.Keyboard, Syntax: raw.Syntax, HostLayout: raw.HostLayout, Unicode: raw.Unicode, RGB: raw.RGB}
	for _, rl := range raw.Layers {
		c.Layers = append(c.Layers, Layer{Name: rl.Name, RGB: rl.RGB})
	}
	for _, rm := range raw.Macros {
		c.Macros = append(c.Macros, Macro{Name: rm.Name})
	}
	for _, rt := range raw.TapDances {
		c.TapDances = append(c.TapDances, TapDance{Name: rt.Name})
	}
	ctx := c.Context()
	var errs []error
	conv := func(n *yaml.Node) string {
		kc, err := fromNode(n, ctx)
		if err != nil {
			errs = append(errs, fmt.Errorf("line %d: %w", n.Line, err))
		}
		return kc
	}
	for i, rl := range raw.Layers {
		ly := &c.Layers[i]
		for _, row := range rl.Keys {
			keys := make([]string, len(row))
			for k := range row {
				keys[k] = conv(&row[k])
			}
			ly.Keys = append(ly.Keys, keys)
		}
		for _, e := range rl.Encoder {
			ly.Encoder = append(ly.Encoder, Encoder{CCW: conv(&e.CCW), CW: conv(&e.CW)})
		}
	}
	for i, rt := range raw.TapDances {
		td := &c.TapDances[i]
		for _, f := range []struct {
			n   *yaml.Node
			dst *string
		}{{&rt.Tap, &td.Tap}, {&rt.Hold, &td.Hold}, {&rt.DoubleTap, &td.DoubleTap}, {&rt.TapHold, &td.TapHold}} {
			if f.n.Kind == 0 {
				continue
			}
			*f.dst = conv(f.n)
		}
	}
	for i, rm := range raw.Macros {
		for _, n := range rm.Steps {
			st, err := stepFromNode(&n, ctx)
			if err != nil {
				errs = append(errs, fmt.Errorf("line %d: macro %s: %w", n.Line, rm.Name, err))
				continue
			}
			c.Macros[i].Steps = append(c.Macros[i].Steps, st)
		}
	}
	if len(errs) > 0 {
		return nil, fmt.Errorf("parse config: %w", errors.Join(errs...))
	}
	return c, nil
}

func stepFromNode(n *yaml.Node, ctx keycode.Context) (macro.Step, error) {
	if n.Kind == yaml.ScalarNode {
		return macro.Step{Text: n.Value}, nil
	}
	if n.Kind != yaml.MappingNode || len(n.Content) != 2 || n.Content[1].Kind != yaml.ScalarNode {
		return macro.Step{}, errors.New(`a step is text, or one of {tap: ...}, {down: ...}, {up: ...}, {wait: ms}`)
	}
	k, v := n.Content[0].Value, n.Content[1].Value
	key := func() (string, error) { return keycode.FromString(v, ctx) }
	switch k {
	case "text":
		return macro.Step{Text: v}, nil
	case "tap", "down", "up":
		kc, err := key()
		if err != nil {
			return macro.Step{}, err
		}
		switch k {
		case "tap":
			return macro.Step{Tap: kc}, nil
		case "down":
			return macro.Step{Down: kc}, nil
		}
		return macro.Step{Up: kc}, nil
	case "wait":
		ms, err := strconv.Atoi(v)
		if err != nil || ms <= 0 {
			return macro.Step{}, fmt.Errorf("wait: %q is not a positive number of milliseconds", v)
		}
		return macro.Step{Wait: ms}, nil
	}
	return macro.Step{}, fmt.Errorf("unknown step %q", k)
}

func fromNode(n *yaml.Node, ctx keycode.Context) (string, error) {
	switch n.Kind {
	case yaml.ScalarNode:
		kc, err := keycode.FromString(n.Value, ctx)
		if err != nil {
			return n.Value, nil // reported by Validate
		}
		return kc, nil
	case yaml.MappingNode:
		m := map[string]string{}
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			if v.Kind != yaml.ScalarNode {
				return "", fmt.Errorf("%s: value must be a single name", k.Value)
			}
			m[k.Value] = v.Value
		}
		return keycode.FromMap(m, ctx)
	case 0:
		return "", errors.New("missing keycode")
	}
	return "", errors.New("a key must be a name or a {tap: ..., hold: ...} style map")
}

// Layout returns the physical layout for the configured keyboard.
func (c *Config) Layout() (*layout.Layout, error) {
	l := layout.Q3ISOEncoder()
	if c.Keyboard != l.Name {
		return nil, fmt.Errorf("unsupported keyboard %q (supported: %s)", c.Keyboard, l.Name)
	}
	return l, nil
}

// Context returns the keycode validation context for this config.
func (c *Config) Context() keycode.Context {
	ctx := keycode.Context{}
	for _, ly := range c.Layers {
		ctx.Layers = append(ctx.Layers, ly.Name)
	}
	for _, m := range c.Macros {
		ctx.MacroNames = append(ctx.MacroNames, m.Name)
	}
	ctx.Macros = len(c.Macros)
	for _, t := range c.TapDances {
		ctx.TapDanceNames = append(ctx.TapDanceNames, t.Name)
	}
	ctx.TapDances = len(c.TapDances)
	return ctx
}

// tapDanceAction checks that kc can be used in a tap dance: keys,
// shortcuts, and layer hold/toggle.
func tapDanceAction(kc, field string, ctx keycode.Context) error {
	a, err := keycode.AnalyzeExpr(kc, ctx)
	if err != nil {
		return err
	}
	switch {
	case a.Kind == keycode.KindKey && a.Key <= 0xFF, a.Kind == keycode.KindShortcut, a.Kind == keycode.KindNone:
		return nil
	case a.Kind == keycode.KindLayer && a.Mode == "toggle":
		return nil
	case a.Kind == keycode.KindLayer && a.Mode == "hold":
		if field != "hold" && field != "tap_hold" {
			return errors.New("holding a layer only works for hold and tap_hold")
		}
		return nil
	}
	return fmt.Errorf("%s cannot be used in a tap dance (use keys, shortcuts or a layer hold/toggle)", kc)
}

// FirmwareOnly returns a canonical description of the settings that only a
// flash can change (layer count, tap dances). Push compares it with what
// was last flashed.
func (c *Config) FirmwareOnly() string {
	ctx := c.Context()
	var b strings.Builder
	fmt.Fprintf(&b, "keyboard %s\nlayers %d\n", c.Keyboard, len(c.Layers))
	enc := func(kc string) string {
		if kc == "" {
			return "-"
		}
		code, err := keycode.Encode(kc, ctx)
		if err != nil {
			return kc
		}
		return fmt.Sprintf("%04X", code)
	}
	for _, t := range c.TapDances {
		fmt.Fprintf(&b, "tapdance %s %s %s %s %s\n", t.Name, enc(t.Tap), enc(t.Hold), enc(t.DoubleTap), enc(t.TapHold))
	}
	for i, ly := range c.Layers {
		if r := ly.RGB; r != nil {
			fmt.Fprintf(&b, "rgb %d %s %s %s\n", i, r.Color, r.Keys, r.Others)
		}
	}
	if c.RGB != nil {
		fmt.Fprintf(&b, "caps %s\n", c.RGB.CapsLock)
	}
	return b.String()
}

// UsesFirmwareFeatures reports whether the config has settings that only
// a flash applies: tap dances or lighting.
func (c *Config) UsesFirmwareFeatures() bool {
	if len(c.TapDances) > 0 || (c.RGB != nil && c.RGB.CapsLock != "") {
		return true
	}
	for _, l := range c.Layers {
		if l.RGB != nil {
			return true
		}
	}
	return false
}

// MacroOptions returns how macro text is typed.
func (c *Config) MacroOptions() macro.Options {
	return macro.Options{Layout: c.Host(), Unicode: c.Unicode}
}

// Host returns the host layout, defaulting to us.
func (c *Config) Host() string {
	if c.HostLayout == "" {
		return "us"
	}
	return c.HostLayout
}

// MacroBuffer returns the encoded VIA macro buffer (NUL-terminated macros).
func (c *Config) MacroBuffer() ([]byte, error) {
	ctx := c.Context()
	var buf []byte
	for _, m := range c.Macros {
		b, err := macro.Encode(m.Steps, c.MacroOptions(), ctx)
		if err != nil {
			return nil, fmt.Errorf("macro %s: %w", m.Name, err)
		}
		buf = append(append(buf, b...), 0)
	}
	return buf, nil
}

// Save writes the config to path.
func (c *Config) Save(path string) error {
	return os.WriteFile(path, c.Marshal(), 0o644)
}

// Validate checks the config against the keyboard layout and keycode rules.
// It returns all problems found, joined.
func (c *Config) Validate() error {
	l, err := c.Layout()
	if err != nil {
		return err
	}
	rows := l.Rows()
	ctx := c.Context()
	seen := map[string]bool{}
	var errs []error
	for _, ly := range c.Layers {
		if ly.Name == "" {
			errs = append(errs, errors.New("layer without a name"))
		} else if seen[ly.Name] {
			errs = append(errs, fmt.Errorf("duplicate layer name %q", ly.Name))
		}
		seen[ly.Name] = true
	}
	if len(c.Layers) == 0 {
		errs = append(errs, errors.New("no layers defined"))
	}
	if h := c.Host(); h != "us" && macro.Layouts[h] == nil {
		errs = append(errs, fmt.Errorf("unknown host_layout %q (supported: %s)", h, strings.Join(macro.LayoutNames, ", ")))
	}
	if c.Unicode != "" && !slices.Contains(macro.UnicodeModes, c.Unicode) {
		errs = append(errs, fmt.Errorf("unknown unicode_input %q (supported: %s)", c.Unicode, strings.Join(macro.UnicodeModes, ", ")))
	}
	mseen := map[string]bool{}
	for _, m := range c.Macros {
		switch {
		case m.Name == "":
			errs = append(errs, errors.New("macro without a name"))
		case mseen[m.Name]:
			errs = append(errs, fmt.Errorf("duplicate macro name %q", m.Name))
		case len(m.Steps) == 0:
			errs = append(errs, fmt.Errorf("macro %s has no steps", m.Name))
		}
		mseen[m.Name] = true
	}
	if c.RGB != nil && c.RGB.CapsLock != "" {
		if _, err := color.Parse(c.RGB.CapsLock); err != nil {
			errs = append(errs, fmt.Errorf("rgb caps_lock: %w", err))
		}
	}
	for _, ly := range c.Layers {
		if r := ly.RGB; r != nil {
			if _, err := color.Parse(r.Color); err != nil {
				errs = append(errs, fmt.Errorf("layer %s rgb: %w", ly.Name, err))
			}
			if r.Keys != "" && r.Keys != "mapped" && r.Keys != "all" {
				errs = append(errs, fmt.Errorf("layer %s rgb: keys must be mapped or all, not %q", ly.Name, r.Keys))
			}
			if r.Others != "" && r.Others != "keep" && r.Others != "off" {
				errs = append(errs, fmt.Errorf("layer %s rgb: others must be keep or off, not %q", ly.Name, r.Others))
			}
		}
	}
	tseen := map[string]bool{}
	for _, t := range c.TapDances {
		switch {
		case t.Name == "":
			errs = append(errs, errors.New("tap dance without a name"))
		case tseen[t.Name]:
			errs = append(errs, fmt.Errorf("duplicate tap dance name %q", t.Name))
		case t.Tap == "":
			errs = append(errs, fmt.Errorf("tap dance %s needs a tap action", t.Name))
		}
		tseen[t.Name] = true
		for _, f := range tapDanceFields {
			kc := *f.get(&t)
			if kc == "" {
				continue
			}
			if err := tapDanceAction(kc, f.name, ctx); err != nil {
				errs = append(errs, fmt.Errorf("tap dance %s %s: %w", t.Name, f.name, err))
			}
		}
	}
	if len(c.Macros) > l.MacroCount {
		errs = append(errs, fmt.Errorf("%d macros defined, the keyboard has %d slots", len(c.Macros), l.MacroCount))
	}
	if buf, err := c.MacroBuffer(); err != nil {
		errs = append(errs, err)
	} else if capacity := c.MacroCapacity(); len(buf) > capacity {
		errs = append(errs, fmt.Errorf("macros need %d bytes, the keyboard has %d with %d layers", len(buf), capacity, len(c.Layers)))
	}
	if len(c.Layers) > MaxLayers {
		errs = append(errs, fmt.Errorf("%d layers defined, at most %d are supported", len(c.Layers), MaxLayers))
	}
	for _, ly := range c.Layers {
		if len(ly.Keys) != len(rows) {
			errs = append(errs, fmt.Errorf("layer %s: has %d rows, want %d", ly.Name, len(ly.Keys), len(rows)))
			continue
		}
		for r, row := range ly.Keys {
			if len(row) != len(rows[r]) {
				errs = append(errs, fmt.Errorf("layer %s row %d: has %d keys, want %d", ly.Name, r+1, len(row), len(rows[r])))
				continue
			}
			for k, kc := range row {
				if err := keycode.Validate(kc, ctx); err != nil {
					errs = append(errs, fmt.Errorf("layer %s row %d key %d: %w", ly.Name, r+1, k+1, err))
				}
			}
		}
		if len(ly.Encoder) > l.Encoders {
			errs = append(errs, fmt.Errorf("layer %s: %d encoders defined, keyboard has %d", ly.Name, len(ly.Encoder), l.Encoders))
		}
		for i, e := range ly.Encoder {
			for dir, kc := range map[string]string{"ccw": e.CCW, "cw": e.CW} {
				if err := keycode.Validate(kc, ctx); err != nil {
					errs = append(errs, fmt.Errorf("layer %s encoder %d %s: %w", ly.Name, i, dir, err))
				}
			}
		}
	}
	return errors.Join(errs...)
}

// keyText renders one keycode for the file in the config's syntax.
func (c *Config) keyText(kc string, ctx keycode.Context) string {
	if c.Syntax == "qmk" {
		return scalar(kc)
	}
	str, m := keycode.Readable(kc, ctx)
	if m == nil {
		return scalar(str)
	}
	var parts []string
	for _, k := range keycode.MapOrder {
		if v, ok := m[k]; ok {
			parts = append(parts, k+": "+scalar(v))
		}
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// Marshal renders the config as YAML with each key row on one aligned line.
func (c *Config) Marshal() []byte {
	ctx := c.Context()
	ctx.Macros, ctx.TapDances = 32, 256
	// Align each column across all layers.
	text := make([][][]string, len(c.Layers))
	width := map[[2]int]int{}
	for l, ly := range c.Layers {
		for r, row := range ly.Keys {
			var cells []string
			for k, kc := range row {
				t := c.keyText(kc, ctx)
				width[[2]int{r, k}] = max(width[[2]int{r, k}], len([]rune(t)))
				cells = append(cells, t)
			}
			text[l] = append(text[l], cells)
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "keyboard: %s\n", scalar(c.Keyboard))
	if c.Syntax != "" {
		fmt.Fprintf(&b, "syntax: %s\n", c.Syntax)
	}
	if c.HostLayout != "" {
		fmt.Fprintf(&b, "host_layout: %s\n", scalar(c.HostLayout))
	}
	if c.Unicode != "" {
		fmt.Fprintf(&b, "unicode_input: %s\n", scalar(c.Unicode))
	}
	if c.RGB != nil && c.RGB.CapsLock != "" {
		fmt.Fprintf(&b, "rgb:\n  caps_lock: %s\n", scalar(c.RGB.CapsLock))
	}
	b.WriteString("layers:\n")
	for l, ly := range c.Layers {
		fmt.Fprintf(&b, "  - name: %s\n", scalar(ly.Name))
		b.WriteString("    keys:\n")
		for r, row := range text[l] {
			b.WriteString("      - [")
			for i, s := range row {
				if i < len(row)-1 {
					s += ","
					b.WriteString(s + strings.Repeat(" ", width[[2]int{r, i}]+2-len([]rune(s))))
				} else {
					b.WriteString(s)
				}
			}
			b.WriteString("]\n")
		}
		if len(ly.Encoder) > 0 {
			b.WriteString("    encoder:\n")
			for _, e := range ly.Encoder {
				fmt.Fprintf(&b, "      - {ccw: %s, cw: %s}\n", c.keyText(e.CCW, ctx), c.keyText(e.CW, ctx))
			}
		}
		if r := ly.RGB; r != nil {
			parts := []string{"color: " + scalar(r.Color)}
			if r.Keys != "" {
				parts = append(parts, "keys: "+r.Keys)
			}
			if r.Others != "" {
				parts = append(parts, "others: "+r.Others)
			}
			fmt.Fprintf(&b, "    rgb: {%s}\n", strings.Join(parts, ", "))
		}
	}
	if len(c.TapDances) > 0 {
		b.WriteString("tap_dances:\n")
		for _, t := range c.TapDances {
			fmt.Fprintf(&b, "  - name: %s\n", scalar(t.Name))
			for _, f := range tapDanceFields {
				if kc := *f.get(&t); kc != "" {
					fmt.Fprintf(&b, "    %s: %s\n", f.name, c.keyText(kc, ctx))
				}
			}
		}
	}
	if len(c.Macros) > 0 {
		b.WriteString("macros:\n")
		for _, m := range c.Macros {
			fmt.Fprintf(&b, "  - name: %s\n", scalar(m.Name))
			var parts []string
			for _, st := range m.Steps {
				switch {
				case st.Text != "":
					parts = append(parts, quoted(st.Text))
				case st.Tap != "":
					parts = append(parts, "{tap: "+c.keyText(st.Tap, ctx)+"}")
				case st.Down != "":
					parts = append(parts, "{down: "+c.keyText(st.Down, ctx)+"}")
				case st.Up != "":
					parts = append(parts, "{up: "+c.keyText(st.Up, ctx)+"}")
				case st.Wait > 0:
					parts = append(parts, fmt.Sprintf("{wait: %d}", st.Wait))
				}
			}
			fmt.Fprintf(&b, "    steps: [%s]\n", strings.Join(parts, ", "))
		}
	}
	return []byte(b.String())
}

// quoted renders s as a double-quoted YAML string.
func quoted(s string) string {
	out, _ := yaml.Marshal(&yaml.Node{Kind: yaml.ScalarNode, Style: yaml.DoubleQuotedStyle, Value: s})
	return strings.TrimSpace(string(out))
}

// scalar quotes a string if it is not safe as a plain YAML flow scalar.
func scalar(s string) string {
	if s == "" || strings.ContainsAny(s, ",[]{}:#&*!|>'\"%@` ") {
		out, _ := yaml.Marshal(s)
		q := strings.TrimSpace(string(out))
		if !strings.HasPrefix(q, "'") && !strings.HasPrefix(q, "\"") {
			q = "'" + strings.ReplaceAll(s, "'", "''") + "'"
		}
		return q
	}
	return s
}
