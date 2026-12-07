package app

import (
	"image/color"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"kSana/internal/editor"
)

func styleColor(c color.RGBA) s.Color {
	return s.RGBA(c.R, c.G, c.B, float32(c.A)/255)
}

// Cache geometry rather than a window-sized bitmap. Filled squares are
// cheap on both Metal and the software renderer, and consume no texture.
type checkerCache struct {
	tiles         []ui.Rect
	width, height float32
}

func (c *checkerCache) paint(p *ui.Painter, r ui.Rect, dark bool, covered ui.Rect) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	if c.width != r.W || c.height != r.H {
		c.tiles = c.tiles[:0]
		for y := float32(0); y < r.H; y += 12 {
			start := float32(0)
			if int(y/12)%2 != 0 {
				start = 12
			}
			for x := start; x < r.W; x += 24 {
				c.tiles = append(c.tiles, ui.Rect{X: x, Y: y, W: min(float32(12), r.W-x), H: min(float32(12), r.H-y)})
			}
		}
		c.width, c.height = r.W, r.H
	}
	first, second := s.RGB(255, 255, 255), s.RGB(244, 245, 247)
	if dark {
		first, second = s.RGB(40, 42, 46), s.RGB(45, 47, 52)
	}
	p.Fill(r, first, 0)
	for _, tile := range c.tiles {
		tile.X += r.X
		tile.Y += r.Y
		// Opaque screenshot pixels hide these cells. Edge cells still draw in
		// full so fractional camera positions retain the original grid alignment.
		if covered.W > 0 && covered.H > 0 && tile.X >= covered.X && tile.Y >= covered.Y && tile.X+tile.W <= covered.X+covered.W && tile.Y+tile.H <= covered.Y+covered.H {
			continue
		}
		p.Fill(tile, second, 0)
	}
}

// Paths are relative to the first point: uniform moves and pans only change
// the painter translation. Zoom changes rebuild geometry to keep edges sharp.
// Draft strokes append new path commands.
// Existing points are immutable except for uniform Mark.Move translations.
type strokeCache struct {
	first *editor.Point
	count int
	zoom  float64
	path  ui.Path
}

func (c *strokeCache) prepare(points []editor.Point, zoom float64) *ui.Path {
	if len(points) == 0 {
		c.first = nil
		c.count = 0
		c.path.Reset()
		return &c.path
	}
	if c.first != &points[0] || len(points) < c.count || c.zoom != zoom {
		c.path.Reset()
		c.count = 0
		c.first = &points[0]
		c.zoom = zoom
	}
	origin := points[0]
	for i := c.count; i < len(points); i++ {
		x, y := float32((points[i].X-origin.X)*zoom), float32((points[i].Y-origin.Y)*zoom)
		if i == 0 {
			c.path.MoveTo(x, y)
		} else {
			c.path.LineTo(x, y)
		}
	}
	c.count = len(points)
	return &c.path
}

func (e *shotEditor) paintPencil(p *ui.Painter, m editor.Mark, cache *strokeCache, dest editor.Rect, z float64) {
	if len(m.Points) == 0 {
		return
	}
	path := cache.prepare(m.Points, z)
	origin := m.Points[0]
	x, y := dest.X+(origin.X-e.doc.Selection.X)*z, dest.Y+(origin.Y-e.doc.Selection.Y)*z
	transform := ui.Translation(float32(x), float32(y))
	p.Transform(transform.Around(0, 0), func() {
		p.StrokePath(path, float32(m.Stroke()*z), styleColor(m.Ink()))
	})
}
