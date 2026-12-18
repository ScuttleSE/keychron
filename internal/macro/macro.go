// Package macro converts readable macro steps to and from QMK's dynamic
// macro byte format (send_string with SS_QMK_PREFIX escapes).
package macro

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/ScuttleSE/keychron/internal/keycode"
)

// Step is one macro step. Exactly one field is set.
type Step struct {
	Text string // typed text
	Tap  string // a key or shortcut (QMK expression), pressed and released
	Down string // a key held down
	Up   string // a key released
	Wait int    // milliseconds
}

// Byte codes from quantum/send_string/send_string_keycodes.h.
const (
	ssPrefix = 1
	ssTap    = 1
	ssDown   = 2
	ssUp     = 3
	ssDelay  = 4
)

const (
	kcLShift = 0xE1
	kcRAlt   = 0xE6
	kcSpace  = 0x2C
)

// stroke is how a character is typed on a host layout.
type stroke struct {
	key   uint16
	shift bool
	altgr bool
	dead  bool // dead key: followed by Space to produce the character
}

// Layouts maps host layout names to their character tables. "us" is
// handled by QMK itself: ASCII is sent as-is.
var Layouts = map[string]map[rune]stroke{"se": swedish()}

// LayoutNames lists the supported host layouts.
var LayoutNames = []string{"us", "se"}

func k(name string) uint16 {
	c, ok := keycode.LookupKey(name)
	if !ok {
		panic("macro: unknown key " + name)
	}
	return c
}

func swedish() map[rune]stroke {
	m := map[rune]stroke{}
	for c := 'a'; c <= 'z'; c++ {
		m[c] = stroke{key: k(string(c))}
		m[c-'a'+'A'] = stroke{key: k(string(c)), shift: true}
	}
	for c := '0'; c <= '9'; c++ {
		m[c] = stroke{key: k(string(c))}
	}
	set := func(chars string, key string, shift, altgr, dead bool) {
		for _, r := range chars {
			m[r] = stroke{key: k(key), shift: shift, altgr: altgr, dead: dead}
		}
	}
	for _, s := range []struct {
		plain, shifted, altgr string
		key                   string
	}{
		{"§", "½", "", "KC_GRV"},
		{"", "!", "", "KC_1"}, {"", "\"", "@", "KC_2"}, {"", "#", "£", "KC_3"}, {"", "¤", "$", "KC_4"},
		{"", "%", "", "KC_5"}, {"", "&", "", "KC_6"}, {"", "/", "{", "KC_7"}, {"", "(", "[", "KC_8"},
		{"", ")", "]", "KC_9"}, {"", "=", "}", "KC_0"},
		{"+", "?", "\\", "KC_MINS"},
		{"å", "Å", "", "KC_LBRC"},
		{"ö", "Ö", "", "KC_SCLN"}, {"ä", "Ä", "", "KC_QUOT"}, {"'", "*", "", "KC_NUHS"},
		{"<", ">", "|", "KC_NUBS"},
		{",", ";", "", "KC_COMM"}, {".", ":", "", "KC_DOT"}, {"-", "_", "", "KC_SLSH"},
	} {
		set(s.plain, s.key, false, false, false)
		set(s.shifted, s.key, true, false, false)
		set(s.altgr, s.key, false, true, false)
	}
	set("´", "KC_EQL", false, false, true)
	set("`", "KC_EQL", true, false, true)
	set("¨", "KC_RBRC", false, false, true)
	set("^", "KC_RBRC", true, false, true)
	set("~", "KC_RBRC", false, true, true)
	set("€", "KC_E", false, true, false)
	m[' '] = stroke{key: k("KC_SPC")}
	m['\n'] = stroke{key: k("KC_ENT")}
	m['\t'] = stroke{key: k("KC_TAB")}
	return m
}

func basicKey(expr string, ctx keycode.Context) (uint16, error) {
	code, err := keycode.Encode(expr, ctx)
	if err != nil {
		return 0, err
	}
	if code > 0xFF {
		return 0, fmt.Errorf("%q is not a plain key", expr)
	}
	return code, nil
}

// Options say how text is typed on the computer.
type Options struct {
	Layout  string // host keyboard layout: us or se
	Unicode string // "" or "ctrl_shift_u": type other characters as Ctrl+Shift+U, hex code, Space
}

// UnicodeModes lists the supported Unicode input methods.
var UnicodeModes = []string{"ctrl_shift_u"}

// Combining marks that a dead key adds, by dead key character.
var deadMarks = map[rune]rune{'´': '\u0301', '`': '\u0300', '¨': '\u0308', '^': '\u0302', '~': '\u0303'}

// compose returns the dead key and base letter that type r, e.g. é = ´ e.
func compose(table map[rune]stroke, r rune) (dead, base stroke, ok bool) {
	d := []rune(norm.NFD.String(string(r)))
	if len(d) != 2 {
		return stroke{}, stroke{}, false
	}
	for dc, mark := range deadMarks {
		if mark != d[1] {
			continue
		}
		ds, ok1 := table[dc]
		bs, ok2 := table[d[0]]
		if ok1 && ok2 && ds.dead && !bs.dead {
			return ds, bs, true
		}
	}
	return stroke{}, stroke{}, false
}

// UntypeableError lists characters that cannot be typed.
type UntypeableError struct {
	Step   int
	Chars  []rune
	Layout string
}

func (e *UntypeableError) Error() string {
	var q []string
	for _, r := range e.Chars {
		q = append(q, fmt.Sprintf("%q (U+%04X)", string(r), r))
	}
	return fmt.Sprintf("step %d: cannot type %s with host layout %s; replace them, or set unicode_input: ctrl_shift_u (works in most GTK/Qt apps)",
		e.Step, strings.Join(q, ", "), e.Layout)
}

func (o Options) unicode() bool { return o.Unicode == "ctrl_shift_u" }

// Encode converts steps to macro bytes (without the terminating NUL).
func Encode(steps []Step, o Options, ctx keycode.Context) ([]byte, error) {
	layout := o.Layout
	if layout == "" {
		layout = "us"
	}
	table := Layouts[layout]
	if table == nil && layout != "us" {
		return nil, fmt.Errorf("unknown host layout %q (supported: %s)", layout, strings.Join(LayoutNames, ", "))
	}
	if o.Unicode != "" && !o.unicode() {
		return nil, fmt.Errorf("unknown unicode_input %q (supported: %s)", o.Unicode, strings.Join(UnicodeModes, ", "))
	}
	var b bytes.Buffer
	key := func(op byte, code uint16) { b.Write([]byte{ssPrefix, op, byte(code)}) }
	typeStroke := func(st stroke) {
		if st.shift {
			key(ssDown, kcLShift)
		}
		if st.altgr {
			key(ssDown, kcRAlt)
		}
		key(ssTap, st.key)
		if st.altgr {
			key(ssUp, kcRAlt)
		}
		if st.shift {
			key(ssUp, kcLShift)
		}
	}
	typeASCII := func(r rune) {
		if table == nil {
			b.WriteByte(byte(r))
			return
		}
		typeStroke(table[r])
	}
	for i, s := range steps {
		switch {
		case s.Text != "":
			var bad []rune
			for _, r := range s.Text {
				if table == nil && (r >= 0x20 && r <= 0x7E || r == '\n' || r == '\t') {
					b.WriteByte(byte(r))
					continue
				}
				if st, ok := table[r]; ok {
					typeStroke(st)
					if st.dead {
						key(ssTap, kcSpace)
					}
					continue
				}
				if d, base, ok := compose(table, r); ok {
					typeStroke(d)
					typeStroke(base)
					continue
				}
				if o.unicode() && r > ' ' {
					// Ctrl+Shift+U, the hex code, Space (IBus, GTK, Qt).
					for _, m := range []uint16{0xE0, 0xE1} {
						key(ssDown, m)
					}
					key(ssTap, k("u"))
					key(ssUp, 0xE1)
					key(ssUp, 0xE0)
					for _, h := range strconv.FormatInt(int64(r), 16) {
						typeASCII(h)
					}
					typeASCII(' ')
					continue
				}
				if !slices.Contains(bad, r) {
					bad = append(bad, r)
				}
			}
			if len(bad) > 0 {
				return nil, &UntypeableError{Step: i + 1, Chars: bad, Layout: layout}
			}
		case s.Tap != "":
			code, err := keycode.Encode(s.Tap, ctx)
			if err != nil {
				return nil, fmt.Errorf("step %d: %w", i+1, err)
			}
			a := keycode.Analyze(code)
			switch a.Kind {
			case keycode.KindKey:
				if code > 0xFF {
					return nil, fmt.Errorf("step %d: %q cannot be used in a macro", i+1, s.Tap)
				}
				key(ssTap, code)
			case keycode.KindShortcut:
				mods := modKeys(a.Mods)
				for _, m := range mods {
					key(ssDown, m)
				}
				key(ssTap, a.Key)
				for j := len(mods) - 1; j >= 0; j-- {
					key(ssUp, mods[j])
				}
			default:
				return nil, fmt.Errorf("step %d: tap takes a key or shortcut, not %q", i+1, s.Tap)
			}
		case s.Down != "" || s.Up != "":
			expr, op := s.Down, byte(ssDown)
			if s.Up != "" {
				expr, op = s.Up, ssUp
			}
			code, err := basicKey(expr, ctx)
			if err != nil {
				return nil, fmt.Errorf("step %d: %w", i+1, err)
			}
			key(op, code)
		case s.Wait > 0:
			b.Write([]byte{ssPrefix, ssDelay})
			b.WriteString(strconv.Itoa(s.Wait))
			b.WriteByte('|')
		default:
			return nil, fmt.Errorf("step %d is empty", i+1)
		}
	}
	return b.Bytes(), nil
}

// modKeys returns the modifier keycodes for a 5-bit mask, in
// ctrl, shift, alt, gui order.
func modKeys(mask uint16) []uint16 {
	base := uint16(0xE0)
	if mask&0x10 != 0 {
		base = 0xE4
	}
	var out []uint16
	for i := uint16(0); i < 4; i++ {
		if mask&(1<<i) != 0 {
			out = append(out, base+i)
		}
	}
	return out
}

// event is one decoded primitive.
type event struct {
	op   byte // 0 = char, ssTap, ssDown, ssUp, ssDelay
	code uint16
	ch   byte
	ms   int
}

func parse(data []byte) ([]event, error) {
	var out []event
	for i := 0; i < len(data); i++ {
		c := data[i]
		if c != ssPrefix {
			out = append(out, event{ch: c})
			continue
		}
		if i+1 >= len(data) {
			return nil, fmt.Errorf("truncated macro")
		}
		op := data[i+1]
		i++
		switch op {
		case ssTap, ssDown, ssUp:
			if i+1 >= len(data) {
				return nil, fmt.Errorf("truncated macro")
			}
			out = append(out, event{op: op, code: uint16(data[i+1])})
			i++
		case ssDelay:
			j := i + 1
			for j < len(data) && data[j] >= '0' && data[j] <= '9' {
				j++
			}
			ms, _ := strconv.Atoi(string(data[i+1 : j]))
			out = append(out, event{op: ssDelay, ms: ms})
			i = j // skips the '|' terminator
		default:
			return nil, fmt.Errorf("unknown macro code %d", op)
		}
	}
	return out, nil
}

// unit is a decoded key press: a typed stroke (a key with only Shift or
// AltGr held), a raw ASCII character, or another event.
type unit struct {
	ev     event
	stroke *stroke
	mods   uint16 // other modifiers held around a tap (a shortcut)
	ch     byte   // raw ASCII
	isChar bool
}

func units(evs []event) []unit {
	isMod := func(c uint16) bool { return c >= 0xE0 && c <= 0xE7 }
	var out []unit
	for i := 0; i < len(evs); i++ {
		e := evs[i]
		if e.op == 0 {
			out = append(out, unit{ch: e.ch, isChar: true})
			continue
		}
		if e.op == ssTap {
			out = append(out, unit{ev: e, stroke: &stroke{key: e.code}})
			continue
		}
		if e.op == ssDown && isMod(e.code) {
			j := i
			var mods []uint16
			for j < len(evs) && evs[j].op == ssDown && isMod(evs[j].code) {
				mods = append(mods, evs[j].code)
				j++
			}
			if j < len(evs) && evs[j].op == ssTap && j+len(mods) < len(evs) {
				ok := true
				for n := range mods {
					if u := evs[j+1+n]; u.op != ssUp || u.code != mods[len(mods)-1-n] {
						ok = false
					}
				}
				if ok {
					st := stroke{key: evs[j].code}
					var mask uint16
					plain := true
					for _, m := range mods {
						switch m {
						case kcLShift:
							st.shift = true
						case kcRAlt:
							st.altgr = true
						default:
							plain = false
						}
						if m >= 0xE4 {
							mask |= 0x10
						}
						mask |= 1 << ((m - 0xE0) % 4)
					}
					u := unit{ev: evs[j]}
					if plain {
						u.stroke = &st
					}
					u.mods = mask
					out = append(out, u)
					i = j + len(mods)
					continue
				}
			}
		}
		out = append(out, unit{ev: e})
	}
	return out
}

// Decode converts macro bytes back to readable steps, recognising typed
// text for the host layout, dead-key letters and Unicode input.
func Decode(data []byte, o Options, ctx keycode.Context) ([]Step, error) {
	evs, err := parse(data)
	if err != nil {
		return nil, err
	}
	layout := o.Layout
	if layout == "" {
		layout = "us"
	}
	reverse := map[stroke]rune{}
	for r, st := range Layouts[layout] {
		if r != '\n' && r != '\t' {
			reverse[st] = r
		}
	}
	us := reverse == nil || len(reverse) == 0
	var steps []Step
	text := func(s string) {
		if n := len(steps); n > 0 && steps[n-1].Text != "" {
			steps[n-1].Text += s
			return
		}
		steps = append(steps, Step{Text: s})
	}
	// charOf returns the plain character a unit types, if any.
	charOf := func(u unit) (rune, bool) {
		if u.isChar {
			return rune(u.ch), true
		}
		if u.stroke != nil && !us {
			if r, ok := reverse[*u.stroke]; ok {
				return r, true
			}
		}
		return 0, false
	}
	isSpace := func(u unit) bool {
		if r, ok := charOf(u); ok {
			return r == ' '
		}
		return u.stroke != nil && *u.stroke == stroke{key: kcSpace}
	}
	us2 := units(evs)
	for i := 0; i < len(us2); i++ {
		u := us2[i]
		// Ctrl+Shift+U, hex digits, Space.
		if o.unicode() && u.mods == 0x03 && u.ev.code == k("u") {
			j, hex := i+1, ""
			for ; j < len(us2); j++ {
				r, ok := charOf(us2[j])
				if !ok || !strings.ContainsRune("0123456789abcdef", r) {
					break
				}
				hex += string(r)
			}
			if hex != "" && j < len(us2) && isSpace(us2[j]) {
				if v, err := strconv.ParseInt(hex, 16, 32); err == nil {
					text(string(rune(v)))
					i = j
					continue
				}
			}
		}
		if u.stroke != nil && !us {
			dead := *u.stroke
			dead.dead = true
			if dc, ok := reverse[dead]; ok && i+1 < len(us2) {
				next := us2[i+1]
				if isSpace(next) {
					text(string(dc))
					i++
					continue
				}
				if br, ok := charOf(next); ok {
					if c := []rune(norm.NFC.String(string(br) + string(deadMarks[dc]))); len(c) == 1 {
						text(string(c))
						i++
						continue
					}
				}
			}
		}
		if r, ok := charOf(u); ok {
			text(string(r))
			continue
		}
		name := func(c uint16) string { return keycode.Decode(c, ctx) }
		switch {
		case u.ev.op == ssDelay:
			steps = append(steps, Step{Wait: u.ev.ms})
		case u.ev.op == ssTap && u.mods != 0:
			steps = append(steps, Step{Tap: keycode.Decode(u.mods<<8|u.ev.code, ctx)})
		case u.ev.op == ssTap:
			steps = append(steps, Step{Tap: name(u.ev.code)})
		case u.ev.op == ssDown:
			steps = append(steps, Step{Down: name(u.ev.code)})
		case u.ev.op == ssUp:
			steps = append(steps, Step{Up: name(u.ev.code)})
		}
	}
	return steps, nil
}

// Describe returns a one-line summary of the steps.
func Describe(steps []Step) string {
	name := func(expr string) string {
		s, m := keycode.Readable(expr, keycode.Context{})
		if m != nil {
			return expr
		}
		return s
	}
	var parts []string
	for _, s := range steps {
		switch {
		case s.Text != "":
			parts = append(parts, strconv.Quote(s.Text))
		case s.Tap != "":
			parts = append(parts, "tap "+name(s.Tap))
		case s.Down != "":
			parts = append(parts, "hold "+name(s.Down))
		case s.Up != "":
			parts = append(parts, "release "+name(s.Up))
		case s.Wait > 0:
			parts = append(parts, fmt.Sprintf("wait %dms", s.Wait))
		}
	}
	return strings.Join(parts, ", ")
}
