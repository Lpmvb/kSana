package app

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"kSana/internal/editor"
)

func testOverlay() *overlay {
	img := image.NewRGBA(image.Rect(0, 0, 1600, 1200))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{212, 225, 240, 255}), image.Point{}, draw.Src)
	return &overlay{doc: &editor.Document{Image: img, Width: 800, Height: 600}, bitmap: ui.NewBitmap(img),
		onActivate: func() {}, onCancel: func() {}, onExport: func(bool) {}}
}

func drag(tt *ui.Tester, x1, y1, x2, y2 float32) {
	tt.MoveTo(pt(x1, y1))
	tt.Press(pt(x1, y1), 0)
	tt.MoveTo(pt(x2, y2))
	tt.Release(pt(x2, y2))
}

func TestOverlaySelectionAnnotationUndoAndExport(t *testing.T) {
	o := testOverlay()
	exports := 0
	save := false
	o.onExport = func(s bool) { exports++; save = s }
	tt := ui.NewTester(o.view, 800, 600)
	drag(tt, 100, 150, 600, 400)
	if got := o.doc.CropBounds(); got != image.Rect(200, 300, 1200, 800) {
		t.Fatalf("wrong selection %v (logical %+v)", got, o.doc.Selection)
	}
	if err := tt.Click("矩形"); err != nil {
		t.Fatal(err)
	}
	drag(tt, 150, 200, 300, 300)
	if len(o.doc.Marks) != 1 || o.doc.Marks[0].Tool != editor.Rectangle {
		t.Fatalf("marks %+v", o.doc.Marks)
	}
	if err := tt.Click("箭头"); err != nil {
		t.Fatal(err)
	}
	drag(tt, 200, 230, 450, 330)
	if len(o.doc.Marks) != 2 {
		t.Fatalf("missing arrow %+v", o.doc.Marks)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if len(o.doc.Marks) != 1 {
		t.Fatal("keyboard undo failed")
	}
	if err := tt.Click("遮挡"); err != nil {
		t.Fatal(err)
	}
	drag(tt, 350, 200, 500, 260)
	if len(o.doc.Marks) != 2 || o.doc.Marks[1].Tool != editor.Redact {
		t.Fatal("redaction failed")
	}
	if tt.FrameRequested() {
		t.Fatal("idle overlay continuously requests frames")
	}
	if dir := os.Getenv("KSANA_ARTIFACTS"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(dir, "overlay-test.png"))
		if err != nil {
			t.Fatal(err)
		}
		if err = png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
		_ = f.Close()
	}
	tt.Key(ui.Cmd, ui.KeyS)
	if exports != 1 || !save {
		t.Fatal("save shortcut failed")
	}
	tt.Key(0, ui.KeyEnter)
	if exports != 2 || save {
		t.Fatal("copy shortcut failed")
	}
}

func TestOverlayFullSelectionCancelAndBitmapReuse(t *testing.T) {
	o := testOverlay()
	canceled := false
	o.onCancel = func() { canceled = true }
	bitmap := o.bitmap
	pixels := &o.doc.Image.Pix[0]
	tt := ui.NewTester(o.view, 800, 600)
	tt.Key(ui.Cmd, ui.KeyA)
	if o.doc.CropBounds() != image.Rect(0, 0, 1600, 1200) {
		t.Fatal("select all failed")
	}
	for i := range 50 {
		tt.MoveTo(pt(float32(200+i), 200))
	}
	if o.bitmap != bitmap || pixels != &o.doc.Image.Pix[0] {
		t.Fatal("pointer movement recreated screenshot or bitmap")
	}
	tt.Key(0, ui.KeyEscape)
	if !canceled {
		t.Fatal("escape did not cancel")
	}
}

func TestSavePNGDoesNotOverwriteAndRoundTrips(t *testing.T) {
	dir := t.TempDir()
	data := []byte("test png bytes")
	first, err := savePNG(dir, data)
	if err != nil {
		t.Fatal(err)
	}
	second, err := savePNG(dir, data)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("screenshot filename collision")
	}
	got, err := os.ReadFile(first)
	if err != nil || string(got) != string(data) {
		t.Fatal("save corrupted data", err)
	}
}
