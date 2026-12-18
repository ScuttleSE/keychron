package firmware

import (
	"strings"
	"testing"

	"github.com/ScuttleSE/keychron/internal/config"
)

func TestFiles(t *testing.T) {
	c := config.Default()
	c.Layers[0].Set(50, "LT(mac_fn, KC_ESC)")
	f, err := Files(c)
	if err != nil {
		t.Fatal(err)
	}
	km := f["keymap.c"]
	for _, s := range []string{
		"enum layers {\n    LAYER_MAC_BASE,\n    LAYER_MAC_FN,\n    LAYER_WIN_BASE,\n    LAYER_WIN_FN,\n};",
		"[LAYER_MAC_BASE] = LAYOUT_tkl_f13_iso(",
		"MO(LAYER_MAC_FN)", "LT(LAYER_MAC_FN, KC_ESC)", "KC_TRNS",
		"[LAYER_WIN_FN] = { ENCODER_CCW_CW(RM_VALD, RM_VALU) },",
	} {
		if !strings.Contains(km, s) {
			t.Errorf("keymap.c missing %q", s)
		}
	}
	if strings.Contains(km, "_______") || strings.Contains(km, "mac_fn") {
		t.Error("keymap.c contains untranslated names")
	}
	if strings.Count(km, "LAYOUT_tkl_f13_iso(") != 4 {
		t.Error("want 4 layers")
	}
	if !strings.Contains(f["rules.mk"], "VIA_ENABLE = yes") || !strings.Contains(f["rules.mk"], "ENCODER_MAP_ENABLE = yes") {
		t.Errorf("rules.mk = %q", f["rules.mk"])
	}
	if !strings.Contains(f["config.h"], "DYNAMIC_KEYMAP_LAYER_COUNT 4") {
		t.Errorf("config.h = %q", f["config.h"])
	}
}

func TestFilesInvalid(t *testing.T) {
	c := config.Default()
	c.Layers[0].Set(0, "KC_BOGUS")
	if _, err := Files(c); err == nil {
		t.Fatal("want error for invalid config")
	}
}

func TestTapDanceC(t *testing.T) {
	c := config.Default()
	c.TapDances = []config.TapDance{
		{Name: "semi", Tap: "KC_SCLN", DoubleTap: "LSFT(KC_SCLN)", Hold: "KC_RCTL"},
		{Name: "esc-fn", Tap: "KC_ESC", Hold: "MO(win_fn)"},
	}
	c.Layers[2].Set(50, "TD(esc-fn)")
	f, err := Files(c)
	if err != nil {
		t.Fatal(err)
	}
	km := f["keymap.c"]
	for _, s := range []string{
		"enum tap_dances {\n    TD_SEMI,\n    TD_ESC_FN,\n};",
		"[TD_SEMI] = {KC_SCLN, KC_RCTL, LSFT(KC_SCLN), KC_NO, KC_NO},",
		"[TD_ESC_FN] = {KC_ESC, MO(LAYER_WIN_FN), KC_NO, KC_NO, KC_NO},",
		"[TD_ESC_FN] = {.fn = {NULL, td_finished, td_reset, NULL}, .user_data = &td_keys[TD_ESC_FN]},",
		"TD(TD_ESC_FN)",
	} {
		if !strings.Contains(km, s) {
			t.Errorf("keymap.c missing %q", s)
		}
	}
	if !strings.Contains(f["rules.mk"], "TAP_DANCE_ENABLE = yes") {
		t.Error("rules.mk missing TAP_DANCE_ENABLE")
	}
}

func TestRGBC(t *testing.T) {
	c := config.Default()
	if f, _ := Files(c); strings.Contains(f["keymap.c"], "rgb_matrix_indicators_advanced_user") {
		t.Fatal("no RGB config should generate no RGB code")
	}
	c.Layers[3].RGB = &config.LayerRGB{Color: "cyan", Others: "off"}
	c.Layers[1].RGB = &config.LayerRGB{Color: "#ff8000", Keys: "all"}
	c.RGB = &config.RGB{CapsLock: "red"}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	f, err := Files(c)
	if err != nil {
		t.Fatal(err)
	}
	km := f["keymap.c"]
	for _, s := range []string{
		"case LAYER_WIN_FN:\n            kc_paint_layer(layer, 0, 255, 255, false, true, led_min, led_max);",
		"case LAYER_MAC_FN:\n            kc_paint_layer(layer, 255, 128, 0, true, false, led_min, led_max);",
		"kc_set_led(CAPS_LOCK_LED_INDEX, 255, 0, 0);",
	} {
		if !strings.Contains(km, s) {
			t.Errorf("keymap.c missing %q", s)
		}
	}
}

func TestRGBOff(t *testing.T) {
	c := config.Default()
	c.Layers[2].RGB = &config.LayerRGB{Color: "off", Keys: "all"}
	f, err := Files(c)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f["keymap.c"], "case LAYER_WIN_BASE:\n            kc_paint_layer(layer, 0, 0, 0, true, false, led_min, led_max);") {
		t.Error("want all LEDs black on win_base")
	}
}
