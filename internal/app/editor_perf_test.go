package app

import (
	"image"
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"kSana/internal/editor"
)

func benchmarkEditor(strokes, points int) *shotEditor {
	doc := &editor.Document{Image: image.NewRGBA(image.Rect(0, 0, 1200, 600)), Width: 1200, Height: 600}
	doc.SelectAll()
	for i := 0; i < strokes; i++ {
		m := editor.Mark{Tool: editor.Pencil, A: editor.Point{X: 40, Y: 30 + float64(i)*30}, Width: 3}
		for j := 0; j < points; j++ {
			m.Points = append(m.Points, editor.Point{X: 40 + 1000*float64(j)/float64(points-1), Y: m.A.Y + 10*math.Sin(float64(j)*.06)})
		}
		m.B = m.Points[len(m.Points)-1]
		doc.Marks = append(doc.Marks, m)
	}
	e := newShotEditor(doc)
	e.fit = false
	return e
}

// Includes MyGo's headless CPU renderer, not GPU presentation latency.
func BenchmarkEditorCanvas(b *testing.B) {
	for _, strokes := range []int{0, 16} {
		name := "Empty"
		if strokes > 0 {
			name = "16x512PointStrokes"
		}
		b.Run(name, func(b *testing.B) {
			e := benchmarkEditor(strokes, 512)
			var box ui.Element
			tt := ui.NewTester(func() {
				box = ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) { e.paintCanvas(p, r, p.Theme()) })
			}, 1240, 706)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				e.pan.X = float64(i % 2)
				box.Repaint()
				tt.Frame()
			}
		})
	}
}

func BenchmarkEditorMoveStroke(b *testing.B) {
	e := benchmarkEditor(1, 8192)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		e.doc.Marks[0].Move(1, -1)
	}
}
