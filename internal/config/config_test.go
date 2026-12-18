package config

import (
	"reflect"
	"strings"
	"testing"

	"github.com/ScuttleSE/keychron/internal/keycode"
	"github.com/ScuttleSE/keychron/internal/layout"
)

func TestLayoutRows(t *testing.T) {
	got := []int{}
	for _, r := range layout.Q3ISOEncoder().Rows() {
		got = append(got, len(r))
	}
	if want := []int{17, 17, 16, 14, 14, 11}; !reflect.DeepEqual(got, want) {
		t.Fatalf("row lengths = %v, want %v", got, want)
	}
}

func TestDefaultValid(t *testing.T) {
	c := Default()
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(c.Layers) != 4 {
		t.Fatalf("got %d layers, want 4", len(c.Layers))
	}
}

func TestMarshalRoundTrip(t *testing.T) {
	c := Default()
	c.Layers[0].Keys[3][0] = "LCTL_T(KC_ESC)"
	c.Layers[0].Keys[5][3] = "LT(mac_fn, KC_SPC)"
	for _, syntax := range []string{"", "qmk"} {
		c.Syntax = syntax
		out := c.Marshal()
		c2, err := Parse(out)
		if err != nil {
			t.Fatalf("parse marshaled: %v\n%s", err, out)
		}
		if err := c2.Validate(); err != nil {
			t.Fatal(err)
		}
		// Same keycodes by value, and writing again gives the same text.
		ctx := c.Context()
		for l := range c.Layers {
			a, b := c.Layers[l].Flat(), c2.Layers[l].Flat()
			for i := range a {
				x, _ := keycode.Encode(a[i], ctx)
				y, _ := keycode.Encode(b[i], ctx)
				if x != y {
					t.Errorf("syntax %q layer %d key %d: %s -> %s", syntax, l, i, a[i], b[i])
				}
			}
		}
		if out2 := c2.Marshal(); string(out2) != string(out) {
			t.Errorf("syntax %q: second write differs:\n%s", syntax, out2)
		}
		if syntax == "qmk" && !reflect.DeepEqual(c.Layers, c2.Layers) {
			t.Error("qmk syntax should keep expressions exactly")
		}
	}
}

func TestValidateErrors(t *testing.T) {
	c := Default()
	c.Layers[1].Keys[0] = c.Layers[1].Keys[0][:5]
	c.Layers[2].Keys[1][1] = "KC_BOGUS"
	c.Layers[3].Encoder[0].CW = "MO(nope)"
	err := c.Validate()
	if err == nil {
		t.Fatal("want errors")
	}
	for _, s := range []string{"has 5 keys", "KC_BOGUS", "nope"} {
		if !strings.Contains(err.Error(), s) {
			t.Errorf("error missing %q: %v", s, err)
		}
	}
}

func TestReadableSyntax(t *testing.T) {
	src := string(Default().Marshal())
	src = strings.Replace(src, "[capslock,", "[{tap: esc, hold: ctrl},", 1)
	src = strings.Replace(src, "[tab,", "[ctrl+shift+t,", 1)
	src = strings.Replace(src, "[lshift,", "[{oneshot: shift},", 1)
	src = strings.Replace(src, "{layer: win_fn}", "{layer: win_fn, mode: toggle}", 1)
	src = strings.Replace(src, "[grave,", "[KC_GRV,", 1)
	c, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	win := c.Layers[0].Flat()
	for i, want := range map[int]string{50: "LCTL_T(KC_ESC)", 34: "LCTL(LSFT(KC_T))", 64: "OSM(MOD_LSFT)", 17: "KC_GRV"} {
		if win[i] != want {
			t.Errorf("key %d = %s, want %s", i, win[i], want)
		}
	}
	if got := c.Layers[2].Flat()[84]; got != "TG(win_fn)" {
		t.Errorf("toggle = %s", got)
	}
	if _, err := Parse([]byte(strings.Replace(src, "{oneshot: shift}", "{tap: esc, hold: banana}", 1))); err == nil ||
		!strings.Contains(err.Error(), "banana") || !strings.Contains(err.Error(), "line ") {
		t.Errorf("want line-numbered error, got %v", err)
	}
}

const macroYAML = `
host_layout: se
macros:
  - name: email
    steps: ["scuttle@hemmalab.se"]
  - name: sig
    steps: ["Med vänliga hälsningar", {tap: enter}, "Scuttle"]
  - name: term
    steps: [{tap: ctrl+alt+t}, {wait: 300}, "htop", {tap: enter}, {down: lshift}, {tap: f5}, {tap: f6}, {up: lshift}]
`

func TestMacros(t *testing.T) {
	src := strings.Replace(string(Default().Marshal()), "[capslock,", "[{macro: email},", 1) + macroYAML
	src = strings.Replace(src, "[tab,", "[{macro: 2},", 1)
	c, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if got := c.Layers[0].Flat()[50]; got != "MC_0" {
		t.Errorf("macro key = %s", got)
	}
	if got := c.Layers[0].Flat()[34]; got != "MC_2" {
		t.Errorf("macro key by number = %s", got)
	}
	if len(c.Macros) != 3 || c.Macros[2].Steps[0].Tap != "LCTL(LALT(KC_T))" || c.Macros[2].Steps[1].Wait != 300 {
		t.Fatalf("macros = %+v", c.Macros)
	}
	out := c.Marshal()
	for _, want := range []string{"host_layout: se", `steps: ["Med vänliga hälsningar", {tap: enter}, "Scuttle"]`, "{macro: email}", "{macro: term}", "{tap: ctrl+alt+t}, {wait: 300}"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	c2, err := Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(c.Macros, c2.Macros) {
		t.Errorf("macro round trip:\n%+v\n%+v", c.Macros, c2.Macros)
	}
	for bad, msg := range map[string]string{
		strings.Replace(src, "{tap: enter}", "{tap: banana}", 1):      "banana",
		strings.Replace(src, "{wait: 300}", "{wait: soon}", 1):        "wait",
		strings.Replace(src, "host_layout: se", "host_layout: xx", 1): "host_layout",
		strings.Replace(src, "{macro: email}", "{macro: nope}", 1):    "nope",
		strings.Replace(src, "name: sig", "name: email", 1):           "duplicate macro",
	} {
		c, err := Parse([]byte(bad))
		if err == nil {
			err = c.Validate()
		}
		if err == nil || !strings.Contains(err.Error(), msg) {
			t.Errorf("want error containing %q, got %v", msg, err)
		}
	}
	// Text that the host layout cannot type is rejected.
	c.HostLayout = "us"
	if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "ä") {
		t.Errorf("want us layout error for ä, got %v", err)
	}
}

const tapDanceYAML = `
tap_dances:
  - name: semi
    tap: semicolon
    double_tap: shift+semicolon
    hold: rctrl
  - name: esc_fn
    tap: esc
    hold: {layer: win_fn}
    tap_hold: {layer: win_fn, mode: toggle}
`

func TestTapDances(t *testing.T) {
	src := strings.Replace(string(Default().Marshal()), "[capslock,", "[{tapdance: esc_fn},", 1) + tapDanceYAML
	c, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if got := c.Layers[0].Flat()[50]; got != "TD(esc_fn)" {
		t.Errorf("key = %s", got)
	}
	want := []TapDance{
		{Name: "semi", Tap: "KC_SCLN", Hold: "KC_RCTL", DoubleTap: "LSFT(KC_SCLN)"},
		{Name: "esc_fn", Tap: "KC_ESC", Hold: "MO(win_fn)", TapHold: "TG(win_fn)"},
	}
	if !reflect.DeepEqual(c.TapDances, want) {
		t.Fatalf("tap dances = %+v", c.TapDances)
	}
	out := c.Marshal()
	if !strings.Contains(string(out), "    hold: {layer: win_fn}\n") || !strings.Contains(string(out), "{tapdance: esc_fn}") {
		t.Errorf("output:\n%s", out)
	}
	c2, err := Parse(out)
	if err != nil || !reflect.DeepEqual(c2.TapDances, want) {
		t.Fatalf("round trip: %v %+v", err, c2)
	}
	for bad, msg := range map[string]string{
		strings.Replace(src, "tap: semicolon", "tap: rgb_toggle", 1):                                                        "cannot be used in a tap dance",
		strings.Replace(src, "double_tap: shift+semicolon", "double_tap: {layer: win_fn}", 1):                               "only works for hold",
		strings.Replace(strings.Replace(src, "name: esc_fn", "name: semi", 1), "{tapdance: esc_fn}", "{tapdance: semi}", 1): "duplicate tap dance",
		strings.Replace(src, "{tapdance: esc_fn}", "{tapdance: x}", 1):                                                      "unknown tap dance",
	} {
		c, err := Parse([]byte(bad))
		if err == nil {
			err = c.Validate()
		}
		if err == nil || !strings.Contains(err.Error(), msg) {
			t.Errorf("want error containing %q, got %v", msg, err)
		}
	}
}

func TestRGBConfig(t *testing.T) {
	src := string(Default().Marshal())
	src = strings.Replace(src, "  - name: win_fn\n", "  - name: win_fn\n    rgb: {color: cyan, others: off}\n", 1)
	src = strings.Replace(src, "layers:\n", "rgb:\n  caps_lock: '#ff0000'\nlayers:\n", 1)
	c, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if r := c.Layers[3].RGB; r == nil || r.Color != "cyan" || r.Others != "off" || c.RGB.CapsLock != "#ff0000" {
		t.Fatalf("rgb = %+v %+v", c.Layers[3].RGB, c.RGB)
	}
	c2, err := Parse(c.Marshal())
	if err != nil || !reflect.DeepEqual(c2.Layers[3].RGB, c.Layers[3].RGB) || c2.RGB.CapsLock != "#ff0000" {
		t.Fatalf("round trip: %v\n%s", err, c.Marshal())
	}
	for bad, msg := range map[string]string{
		strings.Replace(src, "color: cyan", "color: chartreuse", 1): "unknown colour",
		strings.Replace(src, "others: off", "others: dim", 1):       "keep or off",
	} {
		c, err := Parse([]byte(bad))
		if err == nil {
			err = c.Validate()
		}
		if err == nil || !strings.Contains(err.Error(), msg) {
			t.Errorf("want %q, got %v", msg, err)
		}
	}
}
