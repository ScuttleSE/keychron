package keycode

import "testing"

func TestValidate(t *testing.T) {
	ctx := Context{Layers: []string{"base", "fn"}, Macros: 2, TapDances: 1}
	good := []string{
		"KC_A", "_______", "XXXXXXX", "KC_NUHS", "RM_TOGG", "QK_BOOT",
		"MO(1)", "MO(fn)", "TG(base)", "LT(fn, KC_SPC)", "LT(1,KC_A)",
		"MT(MOD_LCTL | MOD_LSFT, KC_ESC)", "LCTL_T(KC_ESC)", "LSFT(KC_1)",
		"LCTL(LSFT(KC_T))", "OSM(MOD_LSFT)", "TD(0)", "QK_MACRO_1", "LM(fn, MOD_LALT)",
	}
	for _, kc := range good {
		if err := Validate(kc, ctx); err != nil {
			t.Errorf("Validate(%q) = %v, want nil", kc, err)
		}
	}
	bad := []string{
		"", "KC_NOPE", "MO(2)", "MO(other)", "MO()", "LT(fn)", "LT(fn, RM_TOGG)",
		"MT(MOD_FOO, KC_A)", "LCTL_T(MO(1))", "TD(1)", "QK_MACRO_2", "FOO(KC_A)",
		"MO(1", "LSFT(KC_A))",
	}
	for _, kc := range bad {
		if err := Validate(kc, ctx); err == nil {
			t.Errorf("Validate(%q) = nil, want error", kc)
		}
	}
}

func TestEncodeKnown(t *testing.T) {
	ctx := Context{Layers: []string{"base", "fn", "x", "y"}, TapDances: 3}
	cases := map[string]uint16{
		"KC_NO": 0x0000, "_______": 0x0001, "KC_A": 0x0004, "KC_ESC": 0x0029, "KC_LOPT": 0x00E2,
		"MO(1)": 0x5221, "MO(fn)": 0x5221, "TO(3)": 0x5203, "TG(fn)": 0x5261, "TT(fn)": 0x52C1,
		"LT(fn, KC_A)": 0x4104, "LCTL_T(KC_ESC)": 0x2129, "RSFT_T(KC_ENT)": 0x3228,
		"MT(MOD_LCTL | MOD_LSFT, KC_A)": 0x2304, "LSFT(KC_1)": 0x021E,
		"LCTL(LSFT(KC_T))": 0x0317, "OSM(MOD_LSFT)": 0x52A2, "TD(2)": 0x5702,
		"LM(fn, MOD_LALT)": 0x5024, "RM_TOGG": 0x7842, "QK_BOOT": 0x7C00,
		"KC_HYPR": 0x0F00, "HYPR(KC_NO)": 0x0F00, "KC_MEH": 0x0700,
	}
	for expr, want := range cases {
		got, err := Encode(expr, ctx)
		if err != nil || got != want {
			t.Errorf("Encode(%q) = 0x%04X, %v; want 0x%04X", expr, got, err, want)
		}
	}
}

func TestDecodeRoundTrip(t *testing.T) {
	ctx := Context{Layers: []string{"base", "fn", "x", "y"}, Macros: 32, TapDances: 256}
	// Every encodable code decodes to an expression that encodes back to it.
	for _, n := range codeNames {
		code := n.Code
		got, err := Encode(Decode(code, ctx), ctx)
		if err != nil || got != code {
			t.Errorf("0x%04X (%s): decoded %q, re-encoded 0x%04X, %v", code, n.Name, Decode(code, ctx), got, err)
		}
	}
	for _, expr := range []string{
		"MO(fn)", "LT(fn, KC_SPC)", "LCTL_T(KC_ESC)", "MT(MOD_LCTL | MOD_LSFT, KC_A)", "LCTL(LSFT(KC_T))",
		"OSM(MOD_LSFT)", "TD(4)", "LM(x, MOD_LALT | MOD_LGUI)", "HYPR(KC_A)", "RCTL(RSFT(KC_B))",
	} {
		code, err := Encode(expr, ctx)
		if err != nil {
			t.Fatalf("%s: %v", expr, err)
		}
		if back, _ := Encode(Decode(code, ctx), ctx); back != code {
			t.Errorf("%s -> 0x%04X -> %s -> 0x%04X", expr, code, Decode(code, ctx), back)
		}
	}
	if d := Decode(0x0F00, ctx); d != "KC_HYPR" {
		t.Errorf("Decode(0x0F00) = %s, want KC_HYPR", d)
	}
	if d, _ := AnalyzeExpr("KC_HYPR", ctx); d.Describe(ctx) != "Hyper (Ctrl+Shift+Alt+Gui)" {
		t.Errorf("Describe(KC_HYPR) = %q", d.Describe(ctx))
	}
	if d := Decode(0x0029, ctx); d != "KC_ESC" {
		t.Errorf("Decode(0x0029) = %s, want KC_ESC", d)
	}
	if d := Decode(0x5221, ctx); d != "MO(fn)" {
		t.Errorf("Decode(MO 1) = %s", d)
	}
}
