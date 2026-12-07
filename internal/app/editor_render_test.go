package app

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"kSana/internal/editor"
)

func TestCachedPencilMatchesCameraAndEdits(t *testing.T) {
	e := benchmarkEditor(1, 64)
	var cache strokeCache
	var cached bool
	var box ui.Element
	zoom := float64(1)
	dest := editor.Rect{X: 20, Y: 30}
	render := func() {
		box = ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			m := e.doc.Marks[0]
			if cached {
				e.paintPencil(p, m, &cache, dest, zoom)
				return
			}
			// Independent reference: project every point directly, as before caching.
			points := make([]editor.Point, len(m.Points))
			for i, pt := range m.Points {
				points[i] = editor.Point{X: dest.X + (pt.X-e.doc.Selection.X)*zoom, Y: dest.Y + (pt.Y-e.doc.Selection.Y)*zoom}
			}
			m.Points = points
			paintMarkAt(p, m, zoom, "")
		})
	}
	tt := ui.NewTester(render, 400, 220)
	compare := func(label string) {
		t.Helper()
		cached = false
		box.Repaint()
		tt.Frame()
		want := image.NewRGBA(tt.Image().Bounds())
		copy(want.Pix, tt.Image().Pix)
		cached = true
		box.Repaint()
		tt.Frame()
		got := tt.Image()
		var errorSum int
		for i, v := range want.Pix {
			errorSum += int(math.Abs(float64(int(v) - int(got.Pix[i]))))
		}
		// Painter transforms and direct projection can round antialiased edges
		// differently. Permit less than one channel level per output pixel.
		if errorSum > got.Rect.Dx()*got.Rect.Dy() {
			saveTestImage(t, "/tmp/ksana-render-diff", "expected.png", want)
			saveTestImage(t, "/tmp/ksana-render-diff", "actual.png", got)
			t.Fatalf("%s: transformed stroke differs: total channel error=%d", label, errorSum)
		}
	}
	// Keep the stroke visible through zoom, clipping, and nonzero crop origins.
	for _, z := range []float64{.25, .5, 1, 1.75, 2} {
		zoom = z
		compare(fmt.Sprintf("zoom=%v", z))
	}
	e.doc.Selection = editor.Rect{X: 25, Y: 10, W: 1100, H: 500}
	dest.X = -35
	zoom = .5
	compare("crop/pan")
	e.history.Record(e.doc)
	e.doc.Marks[0].Move(45, 24)
	compare("move")
	e.undo()
	compare("undo")
	e.redo()
	compare("redo")
	m := &e.doc.Marks[0]
	m.Points = append(m.Points, editor.Point{X: 350, Y: 65})
	compare("append")
	m.Points = m.Points[:8]
	compare("truncate")
	// A replacement stroke may have the same number of points.
	m.Points = append([]editor.Point(nil), m.Points...)
	m.Points[3].Y += 35
	compare("replace")
}

func TestCheckerCacheMatchesThemeResizeAndScale(t *testing.T) {
	var cache checkerCache
	var box ui.Element
	tt := ui.NewTester(func() {
		box = ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) { cache.paint(p, r, p.Theme().Dark, ui.Rect{}) })
	}, 137, 79)
	for _, dark := range []bool{false, true, false} {
		tt.SetDark(dark)
		for _, scale := range []float32{1, 2} {
			tt.SetScale(scale)
			tt.Frame()
			img := tt.Image()
			for _, pt := range []image.Point{{0, 0}, {11, 5}, {12, 5}, {23, 12}, {24, 24}, {136, 78}} {
				want := color.RGBA{255, 255, 255, 255}
				even := (pt.X/12+pt.Y/12)%2 == 0
				if even {
					want = color.RGBA{244, 245, 247, 255}
				}
				if dark {
					want = color.RGBA{40, 42, 46, 255}
					if even {
						want = color.RGBA{45, 47, 52, 255}
					}
				}
				if got := img.RGBAAt(int(float32(pt.X)*scale), int(float32(pt.Y)*scale)); got != want {
					t.Fatalf("dark=%t scale=%v point=%v got=%v want=%v", dark, scale, pt, got, want)
				}
			}
		}
	}
	tt.Resize(193, 101)
	box.Repaint()
	tt.Frame()
	if cache.width != 193 {
		t.Fatal("checker cache did not resize")
	}
	if tt.FrameRequested() {
		t.Fatal("cached canvas requests idle frames")
	}
}

func TestCheckerOcclusionPreservesPixels(t *testing.T) {
	e := testShotEditor()
	if !e.opaque {
		t.Fatal("opaque screenshot not detected")
	}
	var box ui.Element
	tt := ui.NewTester(func() {
		box = ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) { e.paintCanvas(p, r, p.Theme()) })
	}, 823, 517)
	for _, dark := range []bool{false, true} {
		tt.SetDark(dark)
		for _, scale := range []float32{1, 2} {
			tt.SetScale(scale)
			for _, zoom := range []float64{.5, 1, 1.75} {
				e.fit = false
				e.zoom = zoom
				e.pan = editor.Point{X: 13.25, Y: -8.5}
				e.opaque = false
				box.Repaint()
				tt.Frame()
				want := append([]byte(nil), tt.Image().Pix...)
				e.opaque = true
				box.Repaint()
				tt.Frame()
				got := tt.Image().Pix
				for i, v := range want {
					if got[i] != v {
						t.Fatalf("occlusion changed pixel channel %d (dark=%t scale=%v zoom=%v)", i, dark, scale, zoom)
					}
				}
			}
		}
	}
	transparent := &editor.Document{Image: image.NewRGBA(image.Rect(0, 0, 20, 20)), Width: 20, Height: 20}
	if newShotEditor(transparent).opaque {
		t.Fatal("transparent screenshot hides checkerboard")
	}
}
