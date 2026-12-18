package tui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// zones finds clickable regions in a rendered screen. mark wraps text in
// invisible start and end markers; scan removes them and records where
// each marked region ended up. Regions may span several lines.
type zones struct {
	ids   map[string]int
	names []string
	rects map[string]rect
}

type rect struct{ x0, y0, x1, y1 int } // inclusive

func newZones() *zones { return &zones{ids: map[string]int{}, rects: map[string]rect{}} }

// Markers are CSI sequences ending in 'z', which terminals ignore and which
// lipgloss measures as zero width.
func (z *zones) mark(id, s string) string {
	n, ok := z.ids[id]
	if !ok {
		n = len(z.names)
		z.ids[id] = n
		z.names = append(z.names, id)
	}
	return fmt.Sprintf("\x1b[%dz%s\x1b[%dz", 9000+2*n, s, 9001+2*n)
}

// scan strips the markers and records the regions.
func (z *zones) scan(s string) string {
	z.rects = map[string]rect{}
	open := map[int][2]int{}
	var out strings.Builder
	x, y := 0, 0
	for i := 0; i < len(s); {
		if s[i] == '\x1b' && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && (s[j] < 0x40 || s[j] > 0x7E) {
				j++
			}
			if j < len(s) && s[j] == 'z' {
				if n, err := strconv.Atoi(s[i+2 : j]); err == nil && n >= 9000 {
					id := (n - 9000) / 2
					if (n-9000)%2 == 0 {
						open[id] = [2]int{x, y}
					} else if st, ok := open[id]; ok && id < len(z.names) {
						r := rect{st[0], st[1], x - 1, y}
						if old, ok := z.rects[z.names[id]]; ok {
							r.x0, r.y0 = min(r.x0, old.x0), min(r.y0, old.y0)
							r.x1, r.y1 = max(r.x1, old.x1), max(r.y1, old.y1)
						}
						if r.y1 > r.y0 {
							// Multi-line region: widen to the marked lines' extent.
							r.x0 = min(r.x0, st[0])
						}
						z.rects[z.names[id]] = r
						delete(open, id)
					}
					i = j + 1
					continue
				}
			}
			if j < len(s) {
				j++
			}
			out.WriteString(s[i:j])
			i = j
			continue
		}
		if s[i] == '\n' {
			out.WriteByte('\n')
			x, y = 0, y+1
			i++
			continue
		}
		// One grapheme cluster.
		g, _, w, _ := ansi.FirstGraphemeCluster(s[i:], -1)
		out.WriteString(g)
		x += w
		i += len(g)
	}
	return out.String()
}

// at returns the id of the region at x, y, preferring the smallest.
func (z *zones) at(x, y int) string {
	best, area := "", -1
	for id, r := range z.rects {
		if x >= r.x0 && x <= r.x1 && y >= r.y0 && y <= r.y1 {
			a := (r.x1 - r.x0 + 1) * (r.y1 - r.y0 + 1)
			if area < 0 || a < area {
				best, area = id, a
			}
		}
	}
	return best
}
