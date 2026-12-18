package keycode

import "testing"

func TestLabel(t *testing.T) {
	cases := map[string]string{
		"KC_A": "A", "KC_ESC": "Esc", "MO(mac_fn)": "MO …", "TG(1)": "TG 1", "LCTL_T(KC_ESC)": "Esc*",
		"_______": "", "KC_NUHS": "#",
	}
	for in, want := range cases {
		if got := Label(in, 4); got != want {
			t.Errorf("Label(%q) = %q, want %q", in, got, want)
		}
	}
}
