package config

import (
	"strings"
	"testing"

	"github.com/ScuttleSE/keychron/internal/macro"
)

func mustValid(t *testing.T, c *Config) {
	t.Helper()
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestInsertDeleteMoveRename(t *testing.T) {
	c := Default()
	// Numeric and named references, a knob and a tap dance pointing at layers.
	c.Layers[2].Set(50, "LT(3, KC_ESC)")
	c.Layers[3].Encoder[0].CW = "TG(win_base)"
	c.TapDances = []TapDance{{Name: "x", Tap: "KC_A", Hold: "MO(win_fn)"}}
	mustValid(t, c)

	// Insert a copy of win_fn at position 1.
	if err := c.InsertLayer(1, c.CopyLayer(3, "nav")); err != nil {
		t.Fatal(err)
	}
	mustValid(t, c)
	names := []string{}
	for _, l := range c.Layers {
		names = append(names, l.Name)
	}
	if strings.Join(names, ",") != "mac_base,nav,mac_fn,win_base,win_fn" {
		t.Fatalf("names = %v", names)
	}
	if got := c.Layers[3].Flat()[50]; got != "LT(win_fn, KC_ESC)" {
		t.Errorf("numeric ref not renumbered: %s", got)
	}
	if got := c.Layers[0].Flat()[84]; got != "MO(mac_fn)" {
		t.Errorf("named ref changed: %s", got)
	}
	if got := c.TapDances[0].Hold; got != "MO(win_fn)" {
		t.Errorf("tap dance ref: %s", got)
	}
	// Changing the copy does not touch the original.
	c.Layers[1].Set(0, "KC_F13")
	if c.Layers[4].Flat()[0] == "KC_F13" {
		t.Error("copy shares keys with the original")
	}

	// Rename win_fn: every reference follows.
	if err := c.RenameLayer(4, "fn"); err != nil {
		t.Fatal(err)
	}
	mustValid(t, c)
	if c.Layers[3].Flat()[84] != "MO(fn)" || c.Layers[3].Flat()[50] != "LT(fn, KC_ESC)" || c.TapDances[0].Hold != "MO(fn)" {
		t.Errorf("rename: %s %s %s", c.Layers[3].Flat()[84], c.Layers[3].Flat()[50], c.TapDances[0].Hold)
	}
	if err := c.RenameLayer(4, "nav"); err == nil {
		t.Error("duplicate name should fail")
	}
	if err := c.RenameLayer(4, "9x"); err == nil {
		t.Error("bad name should fail")
	}

	// Move fn to the front: indexes change, names stay.
	if err := c.MoveLayer(4, 0); err != nil {
		t.Fatal(err)
	}
	mustValid(t, c)
	if c.Layers[0].Name != "fn" || c.Layers[4].Flat()[84] != "MO(fn)" {
		t.Errorf("move: %s %s", c.Layers[0].Name, c.Layers[4].Flat()[84])
	}

	// Delete fn: references become KC_NO.
	if refs := c.LayerRefs(0); len(refs) != 3 { // MO and LT on win_base, the tap dance hold
		t.Errorf("refs = %+v", refs)
	}
	if err := c.DeleteLayer(0); err != nil {
		t.Fatal(err)
	}
	mustValid(t, c)
	if c.Layers[3].Flat()[84] != "KC_NO" || c.Layers[3].Flat()[50] != "KC_NO" || c.TapDances[0].Hold != "KC_NO" {
		t.Errorf("delete: %s %s %s", c.Layers[3].Flat()[84], c.Layers[3].Flat()[50], c.TapDances[0].Hold)
	}
	if len(c.Layers) != 4 {
		t.Fatalf("layers = %d", len(c.Layers))
	}
}

func TestLayerRefs(t *testing.T) {
	c := Default()
	refs := c.LayerRefs(3)
	if len(refs) != 1 || refs[0].Where != "win_base row 6 key 7" {
		t.Fatalf("refs = %+v", refs)
	}
}

func TestMacroCapacity(t *testing.T) {
	c := Default()
	if c.MacroCapacity() != 1223 {
		t.Fatalf("capacity = %d", c.MacroCapacity())
	}
	l, _ := c.EmptyLayer("extra")
	if err := c.InsertLayer(4, l); err != nil {
		t.Fatal(err)
	}
	if c.MacroCapacity() != 1223-196 {
		t.Fatalf("capacity with 5 layers = %d", c.MacroCapacity())
	}
	mustValid(t, c)
}

func TestDeleteMacroRenumbers(t *testing.T) {
	c := Default()
	for _, n := range []string{"a", "b", "c"} {
		if _, err := c.AddMacro(n, []macro.Step{{Text: n}}); err != nil {
			t.Fatal(err)
		}
	}
	c.Layers[2].Set(0, "MC_0")
	c.Layers[2].Set(1, "MC_1")
	c.Layers[2].Set(2, "MC_2")
	if err := c.DeleteMacro(1); err != nil {
		t.Fatal(err)
	}
	mustValid(t, c)
	f := c.Layers[2].Flat()
	if f[0] != "KC_NO" && f[0] != "MC_0" || f[1] != "KC_NO" || f[2] != "MC_1" {
		t.Fatalf("keys = %v", f[:3])
	}
	if f[0] != "MC_0" {
		t.Errorf("earlier macro changed: %s", f[0])
	}
	if _, err := c.AddMacro("c", nil); err == nil {
		t.Error("duplicate macro name should fail")
	}
}
