package diff

import (
	"strings"
	"testing"

	"github.com/ScuttleSE/keychron/internal/config"
)

func TestConfigs(t *testing.T) {
	old, cur := config.Default(), config.Default()
	if ch := Configs(old, cur); len(ch) != 0 {
		t.Fatalf("identical configs: %v", ch)
	}
	cur.Layers[0].Set(50, "LCTL_T(KC_ESC)")
	cur.Layers[0].Set(79, "KC_LALT") // alias of KC_LOPT: no change
	cur.Layers[3].Encoder[0].CW = "KC_MNXT"
	cur.Layers[1].Name = "mac_fn2"
	ch := Configs(old, cur)
	var lines []string
	for _, c := range ch {
		lines = append(lines, c.String())
	}
	got := strings.Join(lines, "\n")
	want := []string{
		"mac_base row 4 key 1 (Caps Lock): Caps Lock → Tap: Esc · Hold: Ctrl",
		"mac_fn2 name: mac_fn → mac_fn2",
		"win_fn knob 0 ↻: RGB brightness up → Next track",
	}
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("missing %q in:\n%s", w, got)
		}
	}
	if q := ch[0].QMK(); q != "mac_base row 4 key 1 (Caps Lock): KC_CAPS → LCTL_T(KC_ESC)" {
		t.Errorf("QMK() = %q", q)
	}
	// Renaming a layer changes MO(mac_fn) text but MO(1) has the same value.
	if len(ch) != len(want) {
		t.Errorf("got %d changes, want %d:\n%s", len(ch), len(want), got)
	}
}

func TestKeepNames(t *testing.T) {
	old, cur := config.Default(), config.Default()
	cur.Layers[0].Set(79, "KC_LALT")
	cur.Layers[0].Set(0, "KC_F1")
	KeepNames(old, cur)
	if got := cur.Layers[0].Flat()[79]; got != "KC_LOPT" {
		t.Errorf("alias not kept: %s", got)
	}
	if got := cur.Layers[0].Flat()[0]; got != "KC_F1" {
		t.Errorf("real change lost: %s", got)
	}
}
