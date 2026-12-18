// Package layout describes the physical key layout of supported keyboards.
package layout

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
)

//go:embed q3_iso_encoder.json
var q3ISOEncoderJSON []byte

// Key is one physical key, in QMK layout-macro order.
type Key struct {
	Matrix [2]int  `json:"matrix"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	W      float64 `json:"w"`
	H      float64 `json:"h"`
}

// Layout is a keyboard's physical layout and matrix information.
type Layout struct {
	Name        string `json:"name"`
	LayoutMacro string `json:"layout_macro"`
	Source      string `json:"source"`
	Matrix      [2]int `json:"matrix"`
	Encoders    int    `json:"encoders"`
	MacroCount  int    `json:"macro_count"`  // VIA dynamic macro slots
	MacroBuffer int    `json:"macro_buffer"` // VIA dynamic macro bytes`
	Keys        []Key  `json:"keys"`
}

// Q3ISOEncoder returns the layout of the Keychron Q3 ISO with knob.
func Q3ISOEncoder() *Layout {
	l, err := parse(q3ISOEncoderJSON)
	if err != nil {
		panic(err)
	}
	return l
}

func parse(b []byte) (*Layout, error) {
	var l Layout
	if err := json.Unmarshal(b, &l); err != nil {
		return nil, fmt.Errorf("parse layout: %w", err)
	}
	for i := range l.Keys {
		if l.Keys[i].W == 0 {
			l.Keys[i].W = 1
		}
		if l.Keys[i].H == 0 {
			l.Keys[i].H = 1
		}
	}
	return &l, nil
}

// Rows groups key indices into rows the way the QMK layout macro is written:
// in macro order, starting a new row when a key sits clearly below the
// current row. Keys that start higher (the tall ISO Enter) stay in the row
// they are listed in.
func (l *Layout) Rows() [][]int {
	var rows [][]int
	rowY := math.Inf(-1)
	for i, k := range l.Keys {
		if k.Y >= rowY+0.5 {
			rows = append(rows, nil)
			rowY = k.Y
		}
		rows[len(rows)-1] = append(rows[len(rows)-1], i)
	}
	return rows
}
