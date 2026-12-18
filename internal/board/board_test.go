package board

import (
	"strings"
	"testing"

	"github.com/ScuttleSE/keychron/internal/config"
)

func TestPlan(t *testing.T) {
	cur, want := config.Default(), config.Default()
	lay, _ := cur.Layout()
	w, err := Plan(lay, cur, want)
	if err != nil || len(w) != 0 {
		t.Fatalf("identical: %v %v", w, err)
	}
	want.Layers[2].Set(50, "LCTL_T(KC_ESC)")
	want.Layers[2].Set(79, "KC_LGUI") // same code as KC_LWIN: no write
	want.Layers[0].Encoder[0].CW = "KC_MNXT"
	w, err = Plan(lay, cur, want)
	if err != nil {
		t.Fatal(err)
	}
	if len(w) != 2 {
		t.Fatalf("got %d writes, want 2: %+v", len(w), w)
	}
	if w[0] != (Write{Layer: 0, Encoder: 0, CW: true, Code: 0x00AB}) {
		t.Errorf("encoder write = %+v", w[0])
	}
	if w[1] != (Write{Layer: 2, Matrix: [2]int{3, 0}, Encoder: -1, Code: 0x2129}) {
		t.Errorf("key write = %+v", w[1])
	}
	want.Layers = want.Layers[:3]
	if _, err := Plan(lay, cur, want); err == nil {
		t.Error("want layer count error")
	}
}

func TestResultNoKnob(t *testing.T) {
	s := Result{Keys: 1, NoKnob: true, Protocol: 9}.String()
	if !strings.Contains(s, "wrote 1 keycode(s)") || !strings.Contains(s, "protocol 9") {
		t.Fatalf("got %q", s)
	}
}
