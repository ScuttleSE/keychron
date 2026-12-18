// Package color parses colour names and hex values.
package color

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// RGB is a colour.
type RGB struct{ R, G, B uint8 }

var names = map[string]RGB{
	"white": {255, 255, 255}, "red": {255, 0, 0}, "green": {0, 255, 0}, "blue": {0, 0, 255},
	"yellow": {255, 255, 0}, "orange": {255, 128, 0}, "cyan": {0, 255, 255}, "teal": {0, 128, 128},
	"purple": {128, 0, 255}, "magenta": {255, 0, 255}, "pink": {255, 64, 128}, "gold": {255, 192, 0},
	"off": {0, 0, 0}, "black": {0, 0, 0},
}

// Names lists the colour names.
func Names() []string {
	var out []string
	for n := range names {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Parse accepts a colour name or #rrggbb.
func Parse(s string) (RGB, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if c, ok := names[s]; ok {
		return c, nil
	}
	if h, ok := strings.CutPrefix(s, "#"); ok && len(h) == 6 {
		v, err := strconv.ParseUint(h, 16, 32)
		if err == nil {
			return RGB{uint8(v >> 16), uint8(v >> 8), uint8(v)}, nil
		}
	}
	return RGB{}, fmt.Errorf("unknown colour %q (use a name like %s, or #rrggbb)", s, strings.Join(Names(), ", "))
}
