package tui

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/ScuttleSE/keychron/internal/guiterm"
)

// TestRender draws the screen to a PNG without opening a window:
//
//	RENDER=1 OUT=screen.png go test ./internal/tui -run TestRender
//
// RENDER=wiz opens the key editor first.
func TestRender(t *testing.T) {
	if os.Getenv("RENDER") == "" {
		t.Skip()
	}
	lipgloss.SetColorProfile(termenv.TrueColor)
	m := newModel(t)
	cols, rows := 128, 52
	m.Update(tea.WindowSizeMsg{Width: cols, Height: rows})
	m.sel = 50
	m.cfg.Layers[0].Set(50, "LCTL_T(KC_ESC)")
	switch os.Getenv("RENDER") {
	case "wiz":
		m.open(targetKey)
	case "macro":
		m.cfg.HostLayout = "se"
		choose(m, "macro")
		enter(m)
		typeText(m, "sig")
		enter(m)
		press(m, "t")
		typeText(m, "Med vänliga hälsningar")
		enter(m)
		press(m, "a")
		typeText(m, "enter")
		enter(m)
		press(m, "t")
		typeText(m, "Scuttle")
		enter(m)
	}
	f, err := guiterm.NewFonts("monospace", 12, 96)
	if err != nil {
		t.Fatal(err)
	}
	r := guiterm.NewRenderer(f, cols, rows, color.RGBA{0xd0, 0xd0, 0xd0, 255}, color.RGBA{0x14, 0x14, 0x14, 255})
	r.Frame(m.View())
	img := image.NewRGBA(image.Rect(0, 0, cols*f.CellW, rows*f.CellH))
	for i, tile := range r.Tiles {
		if tile == nil {
			continue
		}
		tx, ty := i%r.TilesX, i/r.TilesX
		draw.Draw(img, tile.Bounds().Add(image.Pt(tx*guiterm.TileW*f.CellW, ty*guiterm.TileH*f.CellH)), tile, tile.Bounds().Min, draw.Src)
	}
	out, _ := os.Create(os.Getenv("OUT"))
	defer out.Close()
	png.Encode(out, img)
}
