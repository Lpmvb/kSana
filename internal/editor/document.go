// Package editor holds capture-local, logical coordinates. It has no UI
// or operating-system dependencies, so geometry and export can be tested.
package editor

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
)

type Point struct{ X, Y float64 }
type Rect struct{ X, Y, W, H float64 }

func Between(a, b Point) Rect {
	return Rect{math.Min(a.X, b.X), math.Min(a.Y, b.Y), math.Abs(a.X - b.X), math.Abs(a.Y - b.Y)}
}
func (r Rect) Contains(p Point) bool {
	return p.X >= r.X && p.Y >= r.Y && p.X <= r.X+r.W && p.Y <= r.Y+r.H
}
func (r Rect) Pixels(logicalW, logicalH float64, bounds image.Rectangle) image.Rectangle {
	if logicalW <= 0 || logicalH <= 0 || r.W <= 0 || r.H <= 0 {
		return image.Rectangle{}
	}
	sx, sy := float64(bounds.Dx())/logicalW, float64(bounds.Dy())/logicalH
	return image.Rect(bounds.Min.X+int(math.Floor(r.X*sx)), bounds.Min.Y+int(math.Floor(r.Y*sy)),
		bounds.Min.X+int(math.Ceil((r.X+r.W)*sx)), bounds.Min.Y+int(math.Ceil((r.Y+r.H)*sy))).Intersect(bounds)
}

type Tool uint8

const (
	Select Tool = iota
	Rectangle
	Arrow
	Redact
	Text
	Pencil
	Highlight
	Measure
	Crop
	Eraser
	Picker
)

type Mark struct {
	Tool   Tool
	A, B   Point
	Text   string
	Points []Point
	Color  color.RGBA
	Width  float64
}

func (m Mark) Ink() color.RGBA {
	if m.Color.A == 0 {
		return color.RGBA{255, 64, 77, 255}
	}
	return m.Color
}
func (m Mark) Stroke() float64 {
	if m.Width <= 0 {
		return 3
	}
	return m.Width
}

func (m Mark) Bounds() Rect {
	r := Between(m.A, m.B)
	if m.Tool == Text {
		r = Rect{m.A.X, m.A.Y, float64(len([]rune(m.Text))) * 20, 26}
	}
	if len(m.Points) > 0 {
		lo, hi := m.Points[0], m.Points[0]
		for _, p := range m.Points {
			lo.X = min(lo.X, p.X)
			lo.Y = min(lo.Y, p.Y)
			hi.X = max(hi.X, p.X)
			hi.Y = max(hi.Y, p.Y)
		}
		r = Between(lo, hi)
	}
	return r
}

func (m *Mark) Move(dx, dy float64) {
	m.A.X += dx
	m.A.Y += dy
	m.B.X += dx
	m.B.Y += dy
	for i := range m.Points {
		m.Points[i].X += dx
		m.Points[i].Y += dy
	}
}

type Document struct {
	Image         *image.RGBA
	Width, Height float64
	Selection     Rect
	Marks         []Mark
}

// Snapshot freezes editable geometry for asynchronous export; image pixels
// are immutable and shared. Mark.Move may update live point slices in place.
func (d *Document) Snapshot() Document {
	out := *d
	out.Marks = append([]Mark(nil), d.Marks...)
	for i := range out.Marks {
		out.Marks[i].Points = append([]Point(nil), out.Marks[i].Points...)
	}
	return out
}

func (d *Document) Clamp(p Point) Point {
	return Point{max(0, min(p.X, d.Width)), max(0, min(p.Y, d.Height))}
}
func (d *Document) SelectAll() { d.Selection = Rect{W: d.Width, H: d.Height} }
func (d *Document) Undo() {
	if len(d.Marks) > 0 {
		d.Marks = d.Marks[:len(d.Marks)-1]
	}
}
func (d *Document) CropBounds() image.Rectangle {
	if d.Image == nil {
		return image.Rectangle{}
	}
	return d.Selection.Pixels(d.Width, d.Height, d.Image.Bounds())
}

type TextRenderer func(*image.RGBA, float64, float64, float64, string, color.RGBA)

// Render allocates only the selected output. Original screenshot pixels
// remain immutable and can still be used by the GPU while exporting.
func (d *Document) Render(text TextRenderer) (*image.RGBA, error) {
	crop := d.CropBounds()
	if crop.Empty() {
		return nil, errors.New("请先选择截图区域")
	}
	out := image.NewRGBA(image.Rect(0, 0, crop.Dx(), crop.Dy()))
	draw.Draw(out, out.Bounds(), d.Image, crop.Min, draw.Src)
	sx, sy := float64(d.Image.Rect.Dx())/d.Width, float64(d.Image.Rect.Dy())/d.Height
	mapPoint := func(p Point) Point {
		return Point{p.X*sx - float64(crop.Min.X-d.Image.Rect.Min.X), p.Y*sy - float64(crop.Min.Y-d.Image.Rect.Min.Y)}
	}
	for _, m := range d.Marks {
		ink := m.Ink()
		stroke := m.Stroke() * math.Min(sx, sy)
		a, b := mapPoint(m.A), mapPoint(m.B)
		switch m.Tool {
		case Rectangle:
			r := Between(a, b)
			x, y := r.X, r.Y
			xx, yy := x+r.W, y+r.H
			line(out, Point{x, y}, Point{xx, y}, stroke, ink)
			line(out, Point{xx, y}, Point{xx, yy}, stroke, ink)
			line(out, Point{xx, yy}, Point{x, yy}, stroke, ink)
			line(out, Point{x, yy}, Point{x, y}, stroke, ink)
		case Arrow:
			line(out, a, b, stroke, ink)
			for _, end := range ArrowHead(a, b, 14*math.Min(sx, sy)) {
				line(out, b, end, stroke, ink)
			}
		case Redact:
			r := Between(a, b)
			target := image.Rect(int(math.Floor(r.X)), int(math.Floor(r.Y)), int(math.Ceil(r.X+r.W)), int(math.Ceil(r.Y+r.H)))
			draw.Draw(out, target.Intersect(out.Bounds()), image.NewUniform(color.Black), image.Point{}, draw.Src)
		case Text:
			if text != nil {
				text(out, a.X, a.Y, 20*math.Min(sx, sy), m.Text, ink)
			}
		case Pencil:
			for i := 1; i < len(m.Points); i++ {
				line(out, mapPoint(m.Points[i-1]), mapPoint(m.Points[i]), stroke, ink)
			}
		case Highlight:
			r := Between(a, b)
			target := image.Rect(int(math.Floor(r.X)), int(math.Floor(r.Y)), int(math.Ceil(r.X+r.W)), int(math.Ceil(r.Y+r.H)))
			draw.Draw(out, target.Intersect(out.Bounds()), image.NewUniform(color.NRGBA{ink.R, ink.G, ink.B, 80}), image.Point{}, draw.Over)
		case Measure:
			line(out, a, b, stroke, ink)
			for _, end := range []Point{a, b} {
				line(out, Point{end.X, end.Y - 6*sy}, Point{end.X, end.Y + 6*sy}, stroke, ink)
			}
			if text != nil {
				text(out, (a.X+b.X)/2, (a.Y+b.Y)/2-24*sy, 14*math.Min(sx, sy), fmt.Sprintf("%.0f px", math.Hypot(a.X-b.X, a.Y-b.Y)), ink)
			}
		}
	}
	return out, nil
}

func ArrowHead(a, b Point, length float64) [2]Point {
	angle := math.Atan2(b.Y-a.Y, b.X-a.X)
	return [2]Point{{b.X - length*math.Cos(angle-0.5), b.Y - length*math.Sin(angle-0.5)},
		{b.X - length*math.Cos(angle+0.5), b.Y - length*math.Sin(angle+0.5)}}
}

// line paints a round-capped stroke. Coverage is the distance from a pixel
// center to the segment, with one pixel of antialiasing past the radius.
// Short strokes fill their bounding box. Long diagonals fill only the
// scanline span of the capsule; the box of a 4K diagonal is the whole frame.
func line(img *image.RGBA, a, b Point, width float64, c color.RGBA) {
	if c.A == 0 || img == nil || len(img.Pix) == 0 {
		return
	}
	r := width / 2
	bounds := image.Rect(int(math.Floor(math.Min(a.X, b.X)-r-1)), int(math.Floor(math.Min(a.Y, b.Y)-r-1)),
		int(math.Ceil(math.Max(a.X, b.X)+r+1)), int(math.Ceil(math.Max(a.Y, b.Y)+r+1))).Intersect(img.Bounds())
	if bounds.Empty() {
		return
	}
	if bounds.Dx() > 32 && bounds.Dy() > 32 {
		lineSpan(img, bounds, a, b, r, c)
		return
	}
	lineBox(img, bounds, a, b, r, c)
}

func lineBox(img *image.RGBA, bounds image.Rectangle, a, b Point, r float64, c color.RGBA) {
	vx, vy := b.X-a.X, b.Y-a.Y
	l2 := vx*vx + vy*vy
	cr, cg, cb := float64(c.R), float64(c.G), float64(c.B)
	ink := float64(c.A) / 255
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		py := float64(y) + 0.5
		i := img.PixOffset(bounds.Min.X, y)
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			alpha := strokeAlpha(float64(x)+0.5, py, a.X, a.Y, vx, vy, l2, r, ink)
			if alpha != 0 {
				blendPixel(img.Pix, i, cr, cg, cb, alpha)
			}
			i += 4
		}
	}
}

func lineSpan(img *image.RGBA, bounds image.Rectangle, a, b Point, r float64, c color.RGBA) {
	vx, vy := b.X-a.X, b.Y-a.Y
	l2 := vx*vx + vy*vy
	reach := r + 0.5
	cr, cg, cb := float64(c.R), float64(c.G), float64(c.B)
	ink := float64(c.A) / 255
	minX := float64(bounds.Min.X) - 1
	maxX := float64(bounds.Max.X)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		py := float64(y) + 0.5
		lo, hi, ok := strokeXRange(a, b, py, reach)
		if !ok {
			continue
		}
		if lo < minX {
			lo = minX
		}
		if hi > maxX {
			hi = maxX
		}
		if lo > hi {
			continue
		}
		x0 := int(math.Floor(lo-0.5)) - 1
		x1 := int(math.Ceil(hi-0.5)) + 1
		if x0 < bounds.Min.X {
			x0 = bounds.Min.X
		}
		if x1 >= bounds.Max.X {
			x1 = bounds.Max.X - 1
		}
		if x0 > x1 {
			continue
		}
		i := img.PixOffset(x0, y)
		for x := x0; x <= x1; x++ {
			alpha := strokeAlpha(float64(x)+0.5, py, a.X, a.Y, vx, vy, l2, r, ink)
			if alpha != 0 {
				blendPixel(img.Pix, i, cr, cg, cb, alpha)
			}
			i += 4
		}
	}
}

func strokeAlpha(px, py, ax, ay, vx, vy, l2, r, ink float64) float64 {
	t := 0.0
	if l2 > 0 {
		t = max(0, min(1, ((px-ax)*vx+(py-ay)*vy)/l2))
	}
	return max(0, min(1, r+0.5-math.Hypot(px-(ax+t*vx), py-(ay+t*vy)))) * ink
}

func blendPixel(pix []uint8, i int, cr, cg, cb, alpha float64) {
	pix[i] = uint8(cr*alpha + float64(pix[i])*(1-alpha) + 0.5)
	pix[i+1] = uint8(cg*alpha + float64(pix[i+1])*(1-alpha) + 0.5)
	pix[i+2] = uint8(cb*alpha + float64(pix[i+2])*(1-alpha) + 0.5)
	pix[i+3] = 255
}

// strokeXRange is the x interval of the round capsule at pixel-center y.
// The interval is closed on the boundary; callers pad by a pixel and the
// exact coverage test drops anything outside the radius.
func strokeXRange(a, b Point, py, reach float64) (lo, hi float64, ok bool) {
	lo, hi = math.Inf(1), math.Inf(-1)
	add := func(l, h float64) {
		if l < lo {
			lo = l
		}
		if h > hi {
			hi = h
		}
	}
	addDisc := func(cx, cy float64) {
		dy := py - cy
		if dy > reach || dy < -reach {
			return
		}
		half := math.Sqrt(reach*reach - dy*dy)
		add(cx-half, cx+half)
	}
	addDisc(a.X, a.Y)
	addDisc(b.X, b.Y)

	dx, dy := b.X-a.X, b.Y-a.Y
	length := math.Hypot(dx, dy)
	if length < 1e-12 {
		if lo > hi {
			return 0, 0, false
		}
		return lo, hi, true
	}
	ux, uy := dx/length, dy/length
	relY := py - a.Y
	var pLo, pHi float64
	if math.Abs(uy) < 1e-12 {
		if math.Abs(relY) >= reach {
			if lo > hi {
				return 0, 0, false
			}
			return lo, hi, true
		}
		pLo, pHi = math.Inf(-1), math.Inf(1)
	} else {
		low := -reach - ux*relY
		high := reach - ux*relY
		scale := -uy
		if scale > 0 {
			pLo, pHi = low/scale, high/scale
		} else {
			pLo, pHi = high/scale, low/scale
		}
	}
	var tLo, tHi float64
	if math.Abs(ux) < 1e-12 {
		proj := uy * relY
		if proj < 0 || proj > length {
			if lo > hi {
				return 0, 0, false
			}
			return lo, hi, true
		}
		tLo, tHi = math.Inf(-1), math.Inf(1)
	} else {
		low := -uy * relY
		high := length - uy*relY
		if ux > 0 {
			tLo, tHi = low/ux, high/ux
		} else {
			tLo, tHi = high/ux, low/ux
		}
	}
	if bLo, bHi := math.Max(pLo, tLo), math.Min(pHi, tHi); bLo <= bHi {
		add(a.X+bLo, a.X+bHi)
	}
	if lo > hi {
		return 0, 0, false
	}
	return lo, hi, true
}
