package editor

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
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

func BenchmarkLine(b *testing.B) {
	img := image.NewRGBA(image.Rect(0, 0, 3840, 2160))
	ink := color.RGBA{255, 64, 77, 255}
	b.Run("Diagonal4K", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			line(img, Point{0, 0}, Point{3840, 2160}, 3, ink)
		}
	})
	b.Run("Horizontal4K", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			line(img, Point{0, 1080}, Point{3840, 1080}, 3, ink)
		}
	})
	b.Run("Pencil512", func(b *testing.B) {
		points := make([]Point, 512)
		for i := range points {
			points[i] = Point{X: 3840 * float64(i) / 511, Y: 1080 + 80*math.Sin(float64(i)*0.06)}
		}
		b.ReportAllocs()
		for b.Loop() {
			for i := 1; i < len(points); i++ {
				line(img, points[i-1], points[i], 3, ink)
			}
		}
	})
}

func TestLineMatchesFullBox(t *testing.T) {
	ink := color.RGBA{R: 255, G: 64, B: 77, A: 180}
	opaque := color.RGBA{R: 0, G: 0, B: 255, A: 255}
	cases := []struct {
		name   string
		a, b   Point
		w      float64
		ink    color.RGBA
		bounds image.Rectangle
	}{
		{"short diagonal", Point{2, 2}, Point{70, 40}, 3, ink, image.Rect(0, 0, 80, 60)},
		{"horizontal", Point{2, 30}, Point{70, 30}, 5, opaque, image.Rect(0, 0, 80, 60)},
		{"vertical", Point{10, 2}, Point{10, 50}, 4, ink, image.Rect(0, 0, 80, 60)},
		{"point", Point{40, 30}, Point{40, 30}, 6, opaque, image.Rect(0, 0, 80, 60)},
		{"clipped", Point{-20, -10}, Point{90, 70}, 3, ink, image.Rect(0, 0, 80, 60)},
		{"long diagonal", Point{0, 0}, Point{399, 299}, 4, ink, image.Rect(0, 0, 400, 300)},
		{"shallow", Point{1.5, 2.25}, Point{380.2, 10.7}, 2.5, opaque, image.Rect(0, 0, 400, 300)},
		{"steep", Point{5, 5}, Point{15, 250}, 8, ink, image.Rect(0, 0, 400, 300)},
		{"fat stub", Point{200, 150}, Point{210, 160}, 40, opaque, image.Rect(0, 0, 400, 300)},
		{"reverse", Point{370, 280}, Point{12, 8}, 3, ink, image.Rect(0, 0, 400, 300)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := patterned(tc.bounds)
			want := patterned(tc.bounds)
			line(got, tc.a, tc.b, tc.w, tc.ink)
			referenceLine(want, tc.a, tc.b, tc.w, tc.ink)
			if !bytes.Equal(got.Pix, want.Pix) {
				t.Fatal(firstPixelDiff(got, want))
			}
		})
	}
}

func patterned(bounds image.Rectangle) *image.RGBA {
	img := image.NewRGBA(bounds)
	for i := range img.Pix {
		img.Pix[i] = uint8(i*17 + 3)
	}
	return img
}

func firstPixelDiff(got, want *image.RGBA) string {
	b := got.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			g, w := got.RGBAAt(x, y), want.RGBAAt(x, y)
			if g != w {
				return fmt.Sprintf("pixel %d,%d got %v want %v", x, y, g, w)
			}
		}
	}
	return "pixel buffers differ"
}

// referenceLine is the previous bounding-box rasterizer, kept so a faster
// span fill cannot change exported pixels.
func referenceLine(img *image.RGBA, a, b Point, width float64, c color.RGBA) {
	r := width / 2
	bounds := image.Rect(int(math.Floor(math.Min(a.X, b.X)-r-1)), int(math.Floor(math.Min(a.Y, b.Y)-r-1)),
		int(math.Ceil(math.Max(a.X, b.X)+r+1)), int(math.Ceil(math.Max(a.Y, b.Y)+r+1))).Intersect(img.Bounds())
	vx, vy := b.X-a.X, b.Y-a.Y
	l2 := vx*vx + vy*vy
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			t := float64(0)
			if l2 > 0 {
				t = max(0, min(1, ((px-a.X)*vx+(py-a.Y)*vy)/l2))
			}
			alpha := max(0, min(1, r+0.5-math.Hypot(px-(a.X+t*vx), py-(a.Y+t*vy)))) * float64(c.A) / 255
			if alpha == 0 {
				continue
			}
			i := img.PixOffset(x, y)
			for k, v := range []uint8{c.R, c.G, c.B} {
				img.Pix[i+k] = uint8(float64(v)*alpha + float64(img.Pix[i+k])*(1-alpha) + 0.5)
			}
			img.Pix[i+3] = 255
		}
	}
}

func BenchmarkRenderDiagonalArrow4K(b *testing.B) {
	d := Document{
		Image: image.NewRGBA(image.Rect(0, 0, 3840, 2160)), Width: 3840, Height: 2160,
		Selection: Rect{W: 3840, H: 2160},
		Marks:     []Mark{{Tool: Arrow, A: Point{80, 80}, B: Point{3760, 2080}, Width: 4}},
	}
	b.ReportAllocs()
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
