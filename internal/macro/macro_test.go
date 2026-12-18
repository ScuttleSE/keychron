package macro

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/ScuttleSE/keychron/internal/keycode"
)

var ctx = keycode.Context{}

func TestEncodeUS(t *testing.T) {
	got, err := Encode([]Step{{Text: "hi@x"}, {Tap: "KC_ENT"}, {Wait: 250}, {Tap: "LCTL(LSFT(KC_T))"}}, Options{Layout: "us"}, ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte("hi@x\x01\x01\x28\x01\x04250|\x01\x02\xE0\x01\x02\xE1\x01\x01\x17\x01\x03\xE1\x01\x03\xE0")
	if !bytes.Equal(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	if _, err := Encode([]Step{{Text: "ö"}}, Options{Layout: "us"}, ctx); err == nil {
		t.Error("ö should not be typeable on us")
	}
	if _, err := Encode([]Step{{Tap: "MO(0)"}}, Options{Layout: "us"}, keycode.Context{Layers: []string{"a"}}); err == nil {
		t.Error("layer key in macro should fail")
	}
}

func TestEncodeSwedish(t *testing.T) {
	got, err := Encode([]Step{{Text: "a@Ö~"}}, Options{Layout: "se"}, ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{
		1, 1, 0x04, // a
		1, 2, 0xE6, 1, 1, 0x1F, 1, 3, 0xE6, // AltGr+2 = @
		1, 2, 0xE1, 1, 1, 0x33, 1, 3, 0xE1, // Shift+ö key
		1, 2, 0xE6, 1, 1, 0x30, 1, 3, 0xE6, 1, 1, 0x2C, // AltGr+¨ (dead) then space = ~
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("got % x\nwant % x", got, want)
	}
}

func TestRoundTrip(t *testing.T) {
	for _, layout := range []string{"us", "se"} {
		text := "Hello, World! 123 ~^`"
		if layout == "se" {
			text = "Med vänliga hälsningar, Åsa <a@b.se> {x} [y] | \\ ~ ^ ´ ` € £ ¤ § ½"
		}
		steps := []Step{{Text: text}, {Tap: "KC_ENT"}, {Wait: 100}, {Tap: "LCTL(LALT(KC_T))"}, {Down: "KC_LSFT"}, {Tap: "KC_F5"}, {Tap: "KC_F6"}, {Up: "KC_LSFT"}, {Text: "end"}}
		data, err := Encode(steps, Options{Layout: layout}, ctx)
		if err != nil {
			t.Fatalf("%s: %v", layout, err)
		}
		back, err := Decode(data, Options{Layout: layout}, ctx)
		if err != nil {
			t.Fatalf("%s: %v", layout, err)
		}
		if !reflect.DeepEqual(back, steps) {
			t.Errorf("%s round trip:\n got %+v\nwant %+v", layout, back, steps)
		}
	}
}

func TestHoldCollapsesToShortcut(t *testing.T) {
	data, _ := Encode([]Step{{Down: "KC_LSFT"}, {Tap: "KC_F5"}, {Up: "KC_LSFT"}}, Options{Layout: "us"}, ctx)
	back, _ := Decode(data, Options{Layout: "us"}, ctx)
	if len(back) != 1 || back[0].Tap != "LSFT(KC_F5)" {
		t.Fatalf("got %+v", back)
	}
}

func TestDeadKeyLetters(t *testing.T) {
	se := Options{Layout: "se"}
	got, err := Encode([]Step{{Text: "é"}}, se, ctx)
	if err != nil {
		t.Fatal(err)
	}
	// ´ (dead, KC_EQL) then e: no Space in between.
	if want := []byte{1, 1, 0x2E, 1, 1, 0x08}; !bytes.Equal(got, want) {
		t.Fatalf("é = % x, want % x", got, want)
	}
	text := "Café Über señor crème brûlée naïve Ångström ´ ~"
	data, err := Encode([]Step{{Text: text}}, se, ctx)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Decode(data, se, ctx)
	if err != nil || len(back) != 1 || back[0].Text != text {
		t.Fatalf("round trip = %+v, %v", back, err)
	}
}

func TestUntypeableListsAll(t *testing.T) {
	_, err := Encode([]Step{{Text: "“Hi” — it’s 5°C 😀 “ok”"}}, Options{Layout: "se"}, ctx)
	var ue *UntypeableError
	if !errors.As(err, &ue) {
		t.Fatalf("err = %v", err)
	}
	if string(ue.Chars) != "“”—’°😀" {
		t.Fatalf("chars = %q", string(ue.Chars))
	}
	if !strings.Contains(err.Error(), "unicode_input: ctrl_shift_u") {
		t.Errorf("error should suggest unicode_input: %v", err)
	}
}

func TestUnicodeInput(t *testing.T) {
	for _, layout := range []string{"se", "us"} {
		o := Options{Layout: layout, Unicode: "ctrl_shift_u"}
		text := "“Hi” — 5°C 😀 é"
		data, err := Encode([]Step{{Text: text}, {Tap: "KC_ENT"}}, o, ctx)
		if err != nil {
			t.Fatalf("%s: %v", layout, err)
		}
		back, err := Decode(data, o, ctx)
		if err != nil || len(back) != 2 || back[0].Text != text || back[1].Tap != "KC_ENT" {
			t.Fatalf("%s round trip = %+v, %v", layout, back, err)
		}
	}
	// The sequence for “ (U+201C) on se: Ctrl+Shift+U, 2 0 1 c, Space.
	data, _ := Encode([]Step{{Text: "“"}}, Options{Layout: "se", Unicode: "ctrl_shift_u"}, ctx)
	want := []byte{1, 2, 0xE0, 1, 2, 0xE1, 1, 1, 0x18, 1, 3, 0xE1, 1, 3, 0xE0, 1, 1, 0x1F, 1, 1, 0x27, 1, 1, 0x1E, 1, 1, 0x06, 1, 1, 0x2C}
	if !bytes.Equal(data, want) {
		t.Fatalf("“ = % x\nwant % x", data, want)
	}
}
