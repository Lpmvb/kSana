package editor

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"testing"
)

func TestSelectionPixelMapping(t *testing.T) {
	tests := []struct {
		name         string
		r            Rect
		w, h         float64
		bounds, want image.Rectangle
	}{
		{"retina", Rect{10, 20, 100, 50}, 800, 600, image.Rect(0, 0, 1600, 1200), image.Rect(20, 40, 220, 140)},
		{"fractional rounds out", Rect{0.2, 1.2, 4.2, 3.1}, 100, 100, image.Rect(0, 0, 150, 150), image.Rect(0, 1, 7, 7)},
		{"clamped", Rect{-10, -5, 25, 15}, 100, 100, image.Rect(0, 0, 200, 200), image.Rect(0, 0, 30, 20)},
		{"independent axis scale", Rect{10, 10, 20, 20}, 100, 100, image.Rect(0, 0, 200, 300), image.Rect(20, 30, 60, 90)},
		{"nonzero pixel origin", Rect{10, 10, 20, 20}, 100, 100, image.Rect(50, 80, 250, 280), image.Rect(70, 100, 110, 140)},
		{"empty", Rect{}, 100, 100, image.Rect(0, 0, 200, 200), image.Rectangle{}},
		{"outside", Rect{120, 120, 10, 10}, 100, 100, image.Rect(0, 0, 200, 200), image.Rectangle{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.r.Pixels(tt.w, tt.h, tt.bounds); got != tt.want {
				t.Fatalf("got %v want %v", got, tt.want)
			}
		})
	}
}

func TestReverseSelectionAndClamp(t *testing.T) {
	d := Document{Width: 800, Height: 600}
	got := Between(d.Clamp(Point{900, 650}), d.Clamp(Point{-20, 100}))
	if got != (Rect{0, 100, 800, 500}) {
		t.Fatal(got)
	}
}

func TestRenderCropRedactionAndImmutability(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 200, 200))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	before := bytes.Clone(img.Pix)
	d := Document{Image: img, Width: 100, Height: 100, Selection: Rect{10, 20, 30, 40}, Marks: []Mark{
		{Tool: Redact, A: Point{15, 25}, B: Point{25, 35}},
		{Tool: Rectangle, A: Point{-20, -20}, B: Point{120, 120}},
		{Tool: Arrow, A: Point{-500, 40}, B: Point{-100, 40}},
	}}
	out, err := d.Render(nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.Bounds() != image.Rect(0, 0, 60, 80) {
		t.Fatal(out.Bounds())
	}
	if got := out.RGBAAt(15, 15); got != (color.RGBA{0, 0, 0, 255}) {
		t.Fatalf("redaction leaked: %v", got)
	}
	if got := out.RGBAAt(0, 0); got != (color.RGBA{255, 255, 255, 255}) {
		t.Fatalf("unexpected crop pixel %v", got)
	}
	if !bytes.Equal(img.Pix, before) {
		t.Fatal("export mutated frozen screenshot")
	}
	d.Undo()
	if len(d.Marks) != 2 {
		t.Fatal("undo failed")
	}
}

func TestTextUsesCropLocalPixelCoordinates(t *testing.T) {
	d := Document{Image: image.NewRGBA(image.Rect(0, 0, 400, 200)), Width: 200, Height: 100,
		Selection: Rect{50, 20, 100, 60}, Marks: []Mark{{Tool: Text, A: Point{60, 30}, Text: "中文"}}}
	called := false
	_, err := d.Render(func(img *image.RGBA, x, y, size float64, s string, ink color.RGBA) {
		called = true
		if x != 20 || y != 20 || size != 40 || s != "中文" {
			t.Fatalf("wrong text position %v %v %v %s", x, y, size, s)
		}
	})
	if err != nil || !called {
		t.Fatal(err, called)
	}
}

func TestNoSelectionRejectsExport(t *testing.T) {
	d := Document{Image: image.NewRGBA(image.Rect(0, 0, 100, 100)), Width: 100, Height: 100}
	if _, err := d.Render(nil); err == nil {
		t.Fatal("empty selection exported")
	}
}

func BenchmarkCrop4K(b *testing.B) {
	d := Document{Image: image.NewRGBA(image.Rect(0, 0, 3840, 2160)), Width: 1920, Height: 1080, Selection: Rect{100, 100, 600, 400}}
	b.ReportAllocs()
	b.SetBytes(1200 * 800 * 4)
	b.ResetTimer()
	for b.Loop() {
		if _, err := d.Render(nil); err != nil {
			b.Fatal(err)
		}
	}
}

func TestExtendedToolsExportColorAndMeasurement(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 400, 200))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	d := Document{Image: img, Width: 200, Height: 100, Selection: Rect{0, 0, 200, 100}, Marks: []Mark{
		{Tool: Pencil, Points: []Point{{10, 10}, {30, 10}}, Color: color.RGBA{0, 0, 255, 255}, Width: 3},
		{Tool: Highlight, A: Point{40, 20}, B: Point{60, 40}, Color: color.RGBA{255, 255, 0, 255}},
		{Tool: Measure, A: Point{10, 70}, B: Point{60, 70}},
	}}
	label := ""
	out, err := d.Render(func(_ *image.RGBA, _, _, _ float64, text string, _ color.RGBA) { label = text })
	if err != nil {
		t.Fatal(err)
	}
	if out.RGBAAt(40, 20) != (color.RGBA{0, 0, 255, 255}) {
		t.Fatal("pen color incorrect")
	}
	pixel := out.RGBAAt(100, 60)
	if pixel.R != 255 || pixel.G != 255 || pixel.B < 170 || pixel.B > 180 {
		t.Fatalf("highlight alpha incorrect %v", pixel)
	}
	if label != "100 px" {
		t.Fatalf("wrong measurement %q", label)
	}
}

func TestSnapshotGeometrySurvivesLiveStrokeMove(t *testing.T) {
	d := Document{Marks: []Mark{{Tool: Pencil, A: Point{10, 20}, Points: []Point{{10, 20}, {30, 40}}}}}
	frozen := d.Snapshot()
	d.Marks[0].Move(50, 60)
	if frozen.Marks[0].A != (Point{10, 20}) || frozen.Marks[0].Points[0] != (Point{10, 20}) || frozen.Marks[0].Points[1] != (Point{30, 40}) {
		t.Fatal("background export snapshot changed during a live stroke move")
	}
}
