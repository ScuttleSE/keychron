package keycode

import "testing"

var fctx = Context{Layers: []string{"base", "fn"}}

func TestFromString(t *testing.T) {
	cases := map[string]string{
		"esc": "KC_ESC", "ESC": "KC_ESC", "a": "KC_A", "1": "KC_1", "f12": "KC_F12", "vol+": "KC_VOLU",
		"none": "KC_NO", "_______": "_______", "ctrl+shift+t": "LCTL(LSFT(KC_T))", "ctrl+c": "LCTL(KC_C)",
		"gui+space": "LGUI(KC_SPC)", "altgr+2": "RALT(KC_2)", "KC_GRV": "KC_GRV", "LT(fn, KC_A)": "LT(fn, KC_A)",
		"rgb_toggle": "RM_TOGG", "hyper+a": "HYPR(KC_A)", "hyper": "KC_HYPR", "meh": "KC_MEH",
		"ctrl+shift": "LCTL(LSFT(KC_NO))",
	}
	for in, want := range cases {
		got, err := FromString(in, fctx)
		if err != nil || got != want {
			t.Errorf("FromString(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"banana", "ctrl+banana", "ctrl+rgb_toggle"} {
		if _, err := FromString(bad, fctx); err == nil {
			t.Errorf("FromString(%q): want error", bad)
		}
	}
}

func TestReadableModsOnly(t *testing.T) {
	cases := map[string]string{
		"KC_HYPR": "hyper", "KC_MEH": "meh", "HYPR(KC_A)": "hyper+a", "LCTL(LSFT(KC_NO))": "ctrl+shift",
	}
	for expr, want := range cases {
		got, _ := Readable(expr, fctx)
		if got != want {
			t.Errorf("Readable(%q) = %q, want %q", expr, got, want)
		}
		if back, err := FromString(got, fctx); err != nil || back != expr {
			t.Errorf("FromString(%q) = %q, %v; want %q", got, back, err, expr)
		}
	}
}

func TestFromMap(t *testing.T) {
	cases := []struct {
		m    map[string]string
		want string
	}{
		{map[string]string{"tap": "esc", "hold": "ctrl"}, "LCTL_T(KC_ESC)"},
		{map[string]string{"tap": "a", "hold": "ctrl+shift"}, "MT(MOD_LCTL | MOD_LSFT, KC_A)"},
		{map[string]string{"tap": "space", "layer": "fn"}, "LT(fn, KC_SPC)"},
		{map[string]string{"layer": "fn"}, "MO(fn)"},
		{map[string]string{"layer": "1", "mode": "toggle"}, "TG(fn)"},
		{map[string]string{"layer": "fn", "mode": "oneshot"}, "OSL(fn)"},
		{map[string]string{"layer": "fn", "mods": "alt"}, "LM(fn, MOD_LALT)"},
		{map[string]string{"oneshot": "shift"}, "OSM(MOD_LSFT)"},
		{map[string]string{"oneshot": "rctrl"}, "OSM(MOD_RCTL)"},
	}
	for _, c := range cases {
		got, err := FromMap(c.m, fctx)
		if err != nil || got != c.want {
			t.Errorf("FromMap(%v) = %q, %v; want %q", c.m, got, err, c.want)
		}
		// Readable gives back the same map.
		if s, m := Readable(got, fctx); s != "" || len(m) != len(c.m) {
			t.Errorf("Readable(%s) = %q %v", got, s, m)
		}
	}
	for _, bad := range []map[string]string{
		{"tap": "esc"}, {"tap": "esc", "hold": "fn"}, {"layer": "nope"}, {"layer": "fn", "mode": "sideways"},
		{"tap": "rgb_toggle", "hold": "ctrl"}, {"oneshot": "ctrl+rshift"},
	} {
		if _, err := FromMap(bad, fctx); err == nil {
			t.Errorf("FromMap(%v): want error", bad)
		}
	}
}

func TestDescribe(t *testing.T) {
	cases := map[string]string{
		"LCTL_T(KC_ESC)":   "Tap: Esc · Hold: Ctrl",
		"LT(fn, KC_SPC)":   "Tap: Space · Hold: layer fn",
		"MO(fn)":           "Hold: layer fn",
		"TG(fn)":           "Press: turn layer fn on/off",
		"LCTL(LSFT(KC_T))": "Ctrl+Shift+T",
		"OSM(MOD_LSFT)":    "Shift for the next key only",
		"KC_VOLU":          "Volume up",
		"_______":          "Same as the layer below",
		"KC_NO":            "Nothing (disabled)",
		"RCTL_T(KC_ENT)":   "Tap: Enter · Hold: Right Ctrl",
	}
	for in, want := range cases {
		a, err := AnalyzeExpr(in, fctx)
		if err != nil {
			t.Fatal(err)
		}
		if got := a.Describe(fctx); got != want {
			t.Errorf("Describe(%s) = %q, want %q", in, got, want)
		}
	}
	caps := map[string][2]string{
		"LCTL_T(KC_ESC)": {"Esc", "Ctl"}, "LT(fn, KC_SPC)": {"Spa…", "fn"}, "MO(fn)": {"fn", "hold"},
		"TG(fn)": {"fn", "tog"}, "LCTL(LSFT(KC_T))": {"⌃⇧T", ""}, "OSM(MOD_LSFT)": {"Sft", "1×"}, "KC_A": {"A", ""},
	}
	for in, want := range caps {
		a, _ := AnalyzeExpr(in, fctx)
		if l, n := a.Keycap(fctx, 4); l != want[0] || n != want[1] {
			t.Errorf("Keycap(%s) = %q, %q; want %q", in, l, n, want)
		}
	}
}

func TestAllFriendlyNamesRoundTrip(t *testing.T) {
	for code, i := range infos {
		got, err := FromString(i.friendly, fctx)
		if err != nil {
			t.Fatalf("%s: %v", i.friendly, err)
		}
		if c, _ := Encode(got, fctx); c != code {
			t.Errorf("%s -> %s (0x%04X), want 0x%04X", i.friendly, got, c, code)
		}
		if s, _ := Readable(Decode(code, fctx), fctx); s != i.friendly {
			t.Errorf("Readable(0x%04X) = %q, want %q", code, s, i.friendly)
		}
	}
}
